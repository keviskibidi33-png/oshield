# Cloudflare protection for OzyShield

This directory prepares the outbound Cloudflare Tunnel for the OzyShield web/API hostname.
No token or account credential is stored in the repository.

## Recommended topology

- `cloudflared` runs on VM100 and connects outbound to Cloudflare.
- Origin is OzyShield on `127.0.0.1:7823` (host network in the compose example).
- Only the OzyShield hostname, for example `shield.geofal.com.pe`, is routed by the tunnel.
- Coolify, PostgreSQL, SSH and Proxmox API are never included in the tunnel.

## Activation steps

1. In Cloudflare Zero Trust, create a remotely-managed tunnel for VM100.
2. Add a Public Hostname `shield.geofal.com.pe` pointing to `http://127.0.0.1:7823`.
3. Put the tunnel token in `/data/ozyshield/secrets/cloudflared.env` (0600, outside repo):
   `CLOUDFLARE_TUNNEL_TOKEN=<token>`
4. Start with:
   `docker compose --env-file /data/ozyshield/secrets/cloudflared.env -f deploy/cloudflare/docker-compose.yml up -d`
5. In Cloudflare dashboard configure:
   - SSL/TLS: Full (strict), Always Use HTTPS, HSTS.
   - WAF: Managed Rules + OWASP Core Ruleset.
   - Rate limiting rules:
     - `/v1/auth/login` and `/v1/auth/refresh`: 5 requests per minute per IP.
     - `/v1/chat/*`: 20 requests per minute per IP.
     - `/v1/agent/*`: block from public internet when agents use LAN/Tailscale; otherwise allow only expected agents.
   - Zero Trust Access policy on the web dashboard (email OTP/SSO).
   - Bot Fight Mode enabled carefully; test Android API flows after changes.
6. Verify:
   - `curl -I https://shield.geofal.com.pe` shows TLS and HSTS.
   - `http://192.168.18.250:7823` remains reachable only on LAN/Tailscale.
   - Login, nodes, chat, and agent heartbeats still work.
   - No `cloudflared` token appears in logs.

## Notes for Android

The browser dashboard can be behind Access. The native app needs an API path that does not require interactive browser SSO: keep the app on LAN/Tailscale initially, or use a separate API hostname with WAF + rate limit + OzyShield JWT/device approval, and later mTLS per device. Never embed a Cloudflare Access service token in the APK.
