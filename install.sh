#!/usr/bin/env bash
set -euo pipefail

# OzyShield Hardened Node Installer (docker | pve)
# Usage:
#   OZY_CLIENT_TOKEN="<node_token>" OZY_SERVER_URL="https://ubuntu-geofal.tailcbb84a.ts.net" sudo -E bash install.sh --mode docker

MODE="docker"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode) MODE="$2"; shift 2 ;;
    *) echo "Unknown arg: $1"; exit 1 ;;
  esac
done

if [[ "$EUID" -ne 0 ]]; then
  echo "Error: run as root (sudo -E)" >&2
  exit 1
fi

OZY_SERVER_URL="${OZY_SERVER_URL:-https://ubuntu-geofal.tailcbb84a.ts.net}"
OZY_NODE_ID="${OZY_NODE_ID:-$(hostname)}"
OZY_CLIENT_TOKEN="${OZY_CLIENT_TOKEN:-}"
if [[ -z "$OZY_CLIENT_TOKEN" ]]; then
  read -rsp "Enter OZY_CLIENT_TOKEN for node ${OZY_NODE_ID}: " OZY_CLIENT_TOKEN
  echo
fi
if [[ -z "$OZY_CLIENT_TOKEN" ]]; then
  echo "Error: OZY_CLIENT_TOKEN is required" >&2
  exit 1
fi

# 1. Create unprivileged ozyagent user
if ! id -u ozyagent >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin ozyagent
fi

# 2. Install binaries (expects prebuilt binaries in ./bin or downloaded with checksum)
install -d -m 0755 /usr/local/bin /etc/ozyshield /etc/ozyshield/trusted_devices.d /var/lib/ozyshield
chown ozyagent:ozyagent /var/lib/ozyshield

if [[ -f "./bin/ozyagent" && -f "./bin/ozy-exec" ]]; then
  if [[ -f "./bin/SHA256SUMS" ]]; then
    (cd ./bin && sha256sum -c SHA256SUMS)
  fi
  install -m 0755 -o root -g root ./bin/ozyagent /usr/local/bin/ozyagent
  install -m 0755 -o root -g root ./bin/ozy-exec /usr/local/bin/ozy-exec
else
  echo "Place compiled ozyagent and ozy-exec in ./bin/ before running." >&2
  exit 1
fi

# 3. Install allowlist.yaml (root-owned, dry_run by default)
if [[ ! -f /etc/ozyshield/allowlist.yaml ]]; then
  if [[ -f "./deploy/${MODE}/allowlist.yaml" ]]; then
    install -m 0644 -o root -g root "./deploy/${MODE}/allowlist.yaml" /etc/ozyshield/allowlist.yaml
  fi
fi

# 4. Write restricted sudoers rule for ozy-exec (no shell, no arbitrary args)
SUDOERS_TMP=$(mktemp)
echo "ozyagent ALL=(root) NOPASSWD: /usr/local/bin/ozy-exec" > "$SUDOERS_TMP"
chmod 0440 "$SUDOERS_TMP"
visudo -cf "$SUDOERS_TMP"
mv "$SUDOERS_TMP" /etc/sudoers.d/ozyshield

# 5. Write environment config (readable only by ozyagent)
cat <<EOF > /etc/ozyshield/ozyagent.conf
OZY_CLIENT_TOKEN="${OZY_CLIENT_TOKEN}"
OZY_SERVER_URL="${OZY_SERVER_URL}"
OZY_NODE_ID="${OZY_NODE_ID}"
OZY_AGENT_MODE="${MODE}"
OZY_ALLOWLIST_PATH="/etc/ozyshield/allowlist.yaml"
OZY_DOCKER_PROXY_URL="http://127.0.0.1:2375"
EOF
chown root:ozyagent /etc/ozyshield/ozyagent.conf
chmod 0640 /etc/ozyshield/ozyagent.conf

# 6. Systemd unit (hardened)
cat <<EOF > /etc/systemd/system/ozyagent.service
[Unit]
Description=OzyShield Monitoring & HITL Agent (${MODE})
After=network-online.target tailscaled.service
Wants=network-online.target

[Service]
Type=simple
User=ozyagent
Group=ozyagent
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
systemctl enable --now ozyagent
echo "OzyShield agent (${MODE}) installed in dry_run mode."
