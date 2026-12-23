#!/usr/bin/env bash
set -euo pipefail

# OzyShield hardened node installer (docker | pve)
# The installer authenticates to the central API with the per-node token and
# downloads the exact binaries, checksums and allowlist from that server.

MODE="docker"
NODE_ID="${OZY_NODE_ID:-$(hostname)}"
SERVER_URL="${OZY_SERVER_URL:-https://ubuntu-geofal.tailcbb84a.ts.net}"
TOKEN="${OZY_CLIENT_TOKEN:-}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode) MODE="${2:-}"; shift 2 ;;
    --node) NODE_ID="${2:-}"; shift 2 ;;
    --server) SERVER_URL="${2:-}"; shift 2 ;;
    *) echo "Unknown arg: $1" >&2; exit 1 ;;
  esac
done

if [[ "${EUID}" -ne 0 ]]; then
  echo "Error: run as root (sudo -E bash install.sh)" >&2
  exit 1
fi
if [[ "${MODE}" != "docker" && "${MODE}" != "pve" ]]; then
  echo "Error: --mode must be docker or pve" >&2
  exit 1
fi
if [[ -z "${NODE_ID}" ]]; then
  echo "Error: --node is required" >&2
  exit 1
fi
if [[ -z "${TOKEN}" ]]; then
  echo "Error: OZY_CLIENT_TOKEN is required" >&2
  exit 1
fi

SERVER_URL="${SERVER_URL%/}"
ARTIFACT_BASE="${OZY_ARTIFACT_BASE:-${SERVER_URL}/v1/agent/artifacts}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

fetch_artifact() {
  local name="$1" dest="$2"
  curl -fsSL --retry 3 --max-time 60 \
    -H "Authorization: Bearer ${TOKEN}" \
    "${ARTIFACT_BASE}/${name}" -o "${dest}"
}

case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

# 1. Obtain binaries: local ./bin when present (offline), otherwise download from server.
if [[ -f "./bin/ozyagent" && -f "./bin/ozy-exec" ]]; then
  cp "./bin/ozyagent" "${TMP_DIR}/ozyagent-linux-${ARCH}"
  cp "./bin/ozy-exec" "${TMP_DIR}/ozy-exec-linux-${ARCH}"
else
  fetch_artifact "ozyagent-linux-${ARCH}" "${TMP_DIR}/ozyagent-linux-${ARCH}"
  fetch_artifact "ozy-exec-linux-${ARCH}" "${TMP_DIR}/ozy-exec-linux-${ARCH}"
  fetch_artifact "SHA256SUMS" "${TMP_DIR}/SHA256SUMS"
  (cd "${TMP_DIR}" && grep -E "(ozyagent|ozy-exec)-linux-${ARCH}$" SHA256SUMS | sha256sum -c -)
fi

# 2. Unprivileged agent user and protected directories.
if ! id -u ozyagent >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin ozyagent
fi
# Allow read access to /var/log/syslog when present.
usermod -aG adm ozyagent >/dev/null 2>&1 || true
install -d -m 0755 /usr/local/bin /etc/ozyshield /etc/ozyshield/trusted_devices.d /var/lib/ozyshield /var/lib/ozyshield/artifacts
chown ozyagent:ozyagent /var/lib/ozyshield
install -m 0755 -o root -g root "${TMP_DIR}/ozyagent-linux-${ARCH}" /usr/local/bin/ozyagent
install -m 0755 -o root -g root "${TMP_DIR}/ozy-exec-linux-${ARCH}" /usr/local/bin/ozy-exec

# 3. Install allowlist (root-owned, dry_run by default).
if [[ ! -f /etc/ozyshield/allowlist.yaml ]]; then
  if [[ -f "./deploy/${MODE}/allowlist.yaml" ]]; then
    install -m 0644 -o root -g root "./deploy/${MODE}/allowlist.yaml" /etc/ozyshield/allowlist.yaml
  elif [[ -f "./deploy/vm100/allowlist.yaml" && "${MODE}" == "docker" ]]; then
    install -m 0644 -o root -g root "./deploy/vm100/allowlist.yaml" /etc/ozyshield/allowlist.yaml
  else
    fetch_artifact "allowlist-${MODE}.yaml" "${TMP_DIR}/allowlist-${MODE}.yaml"
    install -m 0644 -o root -g root "${TMP_DIR}/allowlist-${MODE}.yaml" /etc/ozyshield/allowlist.yaml
  fi
fi

# 4. Read-only Docker socket proxy for docker-mode nodes.
if [[ "${MODE}" == "docker" && -S /var/run/docker.sock ]] && command -v docker >/dev/null 2>&1; then
  if docker compose version >/dev/null 2>&1; then
    if ! docker inspect -f '{{.State.Running}}' ozy-docker-proxy 2>/dev/null | grep -qx true; then
      if [[ -f "./deploy/vm100/docker-socket-proxy.yml" ]]; then
        cp "./deploy/vm100/docker-socket-proxy.yml" "${TMP_DIR}/docker-socket-proxy.yml"
      else
        fetch_artifact "docker-socket-proxy.yml" "${TMP_DIR}/docker-socket-proxy.yml"
      fi
      docker rm -f ozy-docker-proxy >/dev/null 2>&1 || true
      docker compose -p ozyshield-docker-proxy -f "${TMP_DIR}/docker-socket-proxy.yml" up -d >/dev/null 2>&1 || true
    fi
  fi
fi

# 5. Restricted sudoers rules: ozy-exec for remediations, plus read-only qm status on pve.
SUDOERS_TMP="$(mktemp)"
echo "ozyagent ALL=(root) NOPASSWD: /usr/local/bin/ozy-exec" > "${SUDOERS_TMP}"
if [[ "${MODE}" == "pve" ]]; then
  QM_BIN="$(command -v qm || echo /usr/sbin/qm)"
  echo "ozyagent ALL=(root) NOPASSWD: ${QM_BIN} status *" >> "${SUDOERS_TMP}"
fi
chmod 0440 "${SUDOERS_TMP}"
visudo -cf "${SUDOERS_TMP}" >/dev/null
install -m 0440 -o root -g root "${SUDOERS_TMP}" /etc/sudoers.d/ozyshield
rm -f "${SUDOERS_TMP}"

# 6. Agent environment file (readable only by root and ozyagent).
cat <<EOF > /etc/ozyshield/ozyagent.conf
OZY_CLIENT_TOKEN="${TOKEN}"
OZY_SERVER_URL="${SERVER_URL}"
OZY_NODE_ID="${NODE_ID}"
OZY_AGENT_MODE="${MODE}"
OZY_ALLOWLIST_PATH="/etc/ozyshield/allowlist.yaml"
OZY_DOCKER_PROXY_URL="http://127.0.0.1:2375"
EOF
chown root:ozyagent /etc/ozyshield/ozyagent.conf
chmod 0640 /etc/ozyshield/ozyagent.conf

# 7. Hardened systemd unit.
cat <<'EOF' > /etc/systemd/system/ozyagent.service
[Unit]
Description=OzyShield Monitoring & HITL Agent
After=network-online.target tailscaled.service
Wants=network-online.target

[Service]
Type=simple
User=ozyagent
Group=ozyagent
SupplementaryGroups=adm
EnvironmentFile=/etc/ozyshield/ozyagent.conf
ExecStart=/usr/local/bin/ozyagent
Restart=always
RestartSec=5
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/ozyshield
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable ozyagent >/dev/null 2>&1 || true
systemctl restart ozyagent
echo "OzyShield agent (${MODE}) installed for node ${NODE_ID}; started in allowlist-configured mode."
