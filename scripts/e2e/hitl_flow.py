#!/usr/bin/env python3
"""Black-box HITL E2E helper for the production OzyShield server.

Reads credentials from environment or a credentials file, never from source.
Required env (or pass --credentials-file):
  OZY_E2E_BASE_URL   e.g. http://192.168.18.250:7823/v1
  OZY_E2E_EMAIL
  OZY_E2E_PASSWORD
Optional:
  OZY_E2E_STATE      JSON state file for test TOTP device (outside repo)
  OZY_E2E_SSH_KEY    private key for root SSH to the node
  OZY_E2E_SSH_HOST   default 192.168.18.250
"""
import argparse
import base64
import hashlib
import hmac
import json
import os
import secrets
import struct
import subprocess
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path

from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec

BASE = os.environ.get("OZY_E2E_BASE_URL", "http://192.168.18.250:7823/v1").rstrip("/")
STATE_PATH = Path(os.environ.get("OZY_E2E_STATE", r"C:\Users\Lenovo\AppData\Local\Temp\opencode\ozyshield_e2e_state.json"))


def load_credentials(args):
    email = os.environ.get("OZY_E2E_EMAIL", "")
    password = os.environ.get("OZY_E2E_PASSWORD", "")
    if args.credentials_file and (not email or not password):
        for line in Path(args.credentials_file).read_text(encoding="utf-8").splitlines():
            if line.startswith("Email: "):
                email = line.split(": ", 1)[1].strip()
            elif line.startswith("Password: "):
                password = line.split(": ", 1)[1].strip()
    if not email or not password:
        raise SystemExit("Missing credentials: set OZY_E2E_EMAIL/OZY_E2E_PASSWORD or --credentials-file")
    return email, password


def api(method, path, body=None, token=None, timeout=30):
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Accept": "application/json", "Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
            return resp.status, json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        raw = e.read().decode(errors="replace")
        try:
            return e.code, json.loads(raw)
        except Exception:
            return e.code, {"error": raw}


def totp_code(secret):
    key = base64.b32decode(secret.upper() + "=" * ((8 - len(secret) % 8) % 8))
    counter = int(time.time()) // 30
    digest = hmac.new(key, struct.pack(">Q", counter), hashlib.sha1).digest()
    offset = digest[-1] & 0x0F
    value = struct.unpack(">I", digest[offset:offset + 4])[0] & 0x7FFFFFFF
    return f"{value % 1000000:06d}"


def load_state():
    if STATE_PATH.exists():
        return json.loads(STATE_PATH.read_text(encoding="utf-8"))
    return {}


def save_state(state):
    STATE_PATH.parent.mkdir(parents=True, exist_ok=True)
    STATE_PATH.write_text(json.dumps(state, indent=2), encoding="utf-8")


def login(email, password):
    st, body = api("POST", "/auth/login", {"email": email, "password": password})
    if st != 200:
        raise SystemExit(f"login failed: {st} {body}")
    return body["access_token"], body.get("user", {})


def ensure_totp(token, state, user):
    if user.get("totp_enabled") and state.get("totp_secret"):
        return state["totp_secret"]
    if user.get("totp_enabled") and not state.get("totp_secret"):
        raise SystemExit("Owner already has TOTP enabled but no test secret is stored; pass/provide state")
    st, setup = api("POST", "/auth/totp/enroll", {}, token)
    if st != 200 or not setup.get("secret"):
        raise SystemExit(f"totp enroll failed: {st} {setup}")
    secret = setup["secret"]
    st, res = api("POST", "/auth/totp/verify", {"code": totp_code(secret)}, token)
    if st != 200:
        raise SystemExit(f"totp verify failed: {st} {res}")
    state["totp_secret"] = secret
    save_state(state)
    return secret


def ssh_run(script_bytes):
    key = os.environ.get("OZY_E2E_SSH_KEY", r"C:\Users\Lenovo\AppData\Local\Temp\opencode\ozy_vm100_ed25519")
    host = os.environ.get("OZY_E2E_SSH_HOST", "root@192.168.18.250")
    r = subprocess.run(
        ["ssh", "-i", key, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=NUL", host, "bash -s"],
        input=script_bytes, capture_output=True, timeout=40,
    )
    if r.returncode != 0:
        raise SystemExit("remote ssh failed: " + r.stderr.decode(errors="replace")[-500:])
    return r.stdout.decode(errors="replace")


def ensure_device(token, state):
    if state.get("device_id") and state.get("device_pem") and state.get("public_pem"):
        st, devices = api("GET", "/devices", token=token)
        if st == 200 and any(d.get("id") == state["device_id"] and not d.get("revoked_at") for d in devices):
            return state["device_id"], state["public_pem"]
    if not state.get("totp_secret"):
        raise SystemExit("Run setup first to configure TOTP")
    key = ec.generate_private_key(ec.SECP256R1())
    priv_pem = key.private_bytes(
        serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption()
    ).decode()
    pub_pem = key.public_key().public_bytes(
        serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo
    ).decode()
    st, start = api("POST", "/devices/enroll/start", {}, token)
    if st != 200 or not start.get("enroll_token"):
        raise SystemExit(f"enroll start failed: {st} {start}")
    st, dev = api("POST", "/devices/enroll/complete", {
        "enroll_token": start["enroll_token"],
        "totp_code": totp_code(state["totp_secret"]),
        "device_name": "OzyShield E2E Autopilot",
        "public_key_pem": pub_pem,
    }, token)
    if st != 201:
        raise SystemExit(f"enroll complete failed: {st} {dev}")
    state["device_id"] = dev["id"]
    state["device_pem"] = priv_pem
    state["public_pem"] = pub_pem
    save_state(state)
    pin_key(dev["id"], pub_pem)
    return dev["id"], pub_pem


def pin_key(device_id, pub_pem):
    encoded = base64.b64encode(pub_pem.encode()).decode()
    script = (
        "set -e\n"
        "mkdir -p /etc/ozyshield/trusted_devices.d\n"
        f"printf '%s' '{encoded}' | base64 -d > /etc/ozyshield/trusted_devices.d/{device_id}.pem\n"
        f"chmod 0644 /etc/ozyshield/trusted_devices.d/{device_id}.pem\n"
        "chown root:root /etc/ozyshield/trusted_devices.d/" + device_id + ".pem\n"
    ).encode()
    ssh_run(script)


def sign_approval(state, incident_id, node_id, action_id, params):
    now = datetime.now(timezone.utc)
    envelope = {
        "v": 1,
        "approval_id": "apr_" + secrets.token_hex(8),
        "incident_id": incident_id,
        "node_id": node_id,
        "action_id": action_id,
        "params": params or {},
        "nonce": secrets.token_hex(16),
        "issued_at": now.isoformat().replace("+00:00", "Z"),
        "expires_at": (now + timedelta(minutes=10)).isoformat().replace("+00:00", "Z"),
        "device_id": state["device_id"],
    }
    raw = json.dumps(envelope, separators=(",", ":")).encode()
    priv = serialization.load_pem_private_key(state["device_pem"].encode(), password=None)
    sig = priv.sign(raw, ec.ECDSA(hashes.SHA256()))
    return base64.b64encode(raw).decode(), base64.b64encode(sig).decode()


def submit_approval(token, state, incident_id, action_id, params, totp):
    payload_b64, sig_b64 = sign_approval(state, incident_id, "vm100", action_id, params)
    st, body = api("POST", "/approvals", {"payload_b64": payload_b64, "sig_b64": sig_b64, "totp_code": totp}, token)
    if st != 201:
        raise SystemExit(f"approval failed: {st} {body}")
    return body


def wait_action(token, action_id, timeout=70):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        try:
            st, body = api("GET", "/actions", token=token)
        except Exception:
            time.sleep(2)
            continue
        acts = body.get("actions", []) if isinstance(body, dict) else body
        for a in acts:
            if a.get("id") == action_id:
                last = a
                if a.get("status") in ("completed", "failed", "cancelled"):
                    return a
        time.sleep(2)
    return last


def cmd_setup(args, token, user, state):
    secret = ensure_totp(token, state, user)
    device_id, _ = ensure_device(token, state)
    print(json.dumps({"ok": True, "device_id": device_id, "totp_ready": True, "state_path": str(STATE_PATH)}))


def cmd_approve(args, token, user, state):
    if not state.get("device_id"):
        ensure_totp(token, state, user)
        ensure_device(token, state)
    if args.incident:
        st, incidents = api("GET", "/incidents", token=token)
        inc = next((i for i in incidents if i.get("id") == args.incident), None)
        if not inc:
            raise SystemExit("incident not found")
        incident_id = inc["id"]
        action_id = args.action or inc.get("proposed_action")
        params = json.loads(args.params) if args.params else (inc.get("proposed_params") or {})
    else:
        incident_id = args.incident_id
        action_id = args.action
        params = json.loads(args.params) if args.params else {}
    if not incident_id or not action_id:
        raise SystemExit("need incident_id and action_id")
    totp = totp_code(state["totp_secret"]) if state.get("totp_secret") else ""
    act = submit_approval(token, state, incident_id, action_id, params, totp)
    print(json.dumps({"approved_action": act.get("id"), "status": act.get("status"), "action_id": act.get("action_id"), "params": act.get("params")}))
    final = wait_action(token, act["id"])
    print(json.dumps({"action_final": final}, ensure_ascii=False))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--credentials-file")
    sub = parser.add_subparsers(dest="cmd", required=True)
    sub.add_parser("setup")
    p_app = sub.add_parser("approve")
    p_app.add_argument("--incident")
    p_app.add_argument("--incident-id")
    p_app.add_argument("--action")
    p_app.add_argument("--params")
    p_app.add_argument("--wait", action="store_true")
    args = parser.parse_args()
    email, password = load_credentials(args)
    token, user = login(email, password)
    state = load_state()
    if args.cmd == "setup":
        cmd_setup(args, token, user, state)
    elif args.cmd == "approve":
        cmd_approve(args, token, user, state)


if __name__ == "__main__":
    main()
