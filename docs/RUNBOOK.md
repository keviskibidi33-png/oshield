# OzyShield Operations Runbook

## 1. Exposición exclusiva por Tailscale (VM 100)
1. En VM 100 (`ubuntu-geofal`), unir el host al tailnet:
   ```bash
   sudo tailscale up
   ```
   Verificar que quede accesible como `ubuntu-geofal.tailcbb84a.ts.net`.
2. En Coolify, quitar cualquier dominio público (`shield.geofal.com.pe`) y publicar el puerto solo en la IP Tailscale de VM 100 (`OZY_BIND_IP=100.x.y.z`).
3. Exponer HTTPS válido dentro del tailnet con `tailscale serve`:
   ```bash
   sudo tailscale serve --bg https / http://127.0.0.1:8080
   ```
4. En `pve`, generar certificado TLS para break-glass:
   ```bash
   sudo tailscale cert pve.tailcbb84a.ts.net
   ```

## 2. Despliegue inicial seguro (`dry_run` -> `enforce`)
1. Levantar `deploy/vm100/docker-socket-proxy.yml` en VM 100.
2. Instalar `ozyagent` + `ozy-exec` en VM 100 (`--mode docker`) y en `pve` (`--mode pve`). Ambos arrancan en `mode: dry_run`.
3. Registrar la llave pública del celular en cada nodo:
   ```bash
   sudo ozyagent trust-device <device_id> /tmp/device_pub.pem
   ```
4. Probar simulacros (`docker stop ozy-canary`, detener temporalmente OzyShield para probar Modo Contingencia).
5. Editar `/etc/ozyshield/allowlist.yaml` y cambiar `mode: dry_run` a `mode: enforce` manualmente cuando todo esté verificado.

## 3. Pérdida o robo del celular
1. Revocar el dispositivo en el servidor (`devices.revoked_at = NOW()`).
2. Eliminar su `.pem` de `/etc/ozyshield/trusted_devices.d/` en `vm100` y `pve`.
3. Rotar el secreto TOTP del `owner` y los tokens de sesión (`refresh_tokens`).
