# OzyShield Autopilot — Estado y Bitácora

> Documento de continuidad para no perder contexto entre sesiones/ventanas.
> **Nunca guardar contraseñas, tokens, API keys ni llaves privadas en este archivo.**

## Objetivo activo
Dejar OzyShield funcional de punta a punta para el servidor de Geofal:
- Auditoría real de infraestructura.
- Agentes reales en `vm100` y `pve`.
- HITL con biometría/TOTP y allowlist.
- Acciones de contenedor: iniciar, reiniciar y detener (`docker.start`, `docker.restart`, `docker.stop`).
- Pruebas E2E reales contra servidor/BD/agente/Docker y revisión de logs.
- APK Android debug y luego release firmada.
- Autopilot persistente con corrección hasta 3 corridas E2E limpias consecutivas.

## Estado actual del repositorio (2026-12-22)
### Implementado y probado
- Backend Go: autenticación JWT/refresh, TOTP, roles, dispositivos, chat IA, planes, acciones, cancelación, auditoría append-only.
- Endpoints: `GET /v1/actions`, `POST /v1/actions/{id}/cancel`.
- HITL: firma ECDSA P-256, TOTP para riesgo alto, nonces, doble verificación servidor + nodo.
- `docker.stop` agregado al catálogo:
  - `shared/catalog`: validación y riesgo medio.
  - `agent/executor`: `docker stop --time 30 <container>`.
  - `agent/actions/verify.go`: verificación de contenedor detenido.
  - Prompts IA actualizados.
- UI: diseño de incidente, plan IA, botones, actividad del agente en sidebar, cancelar acción.
- `system` compilado y sincronizado con Android (`npx cap sync android`).
- Credenciales locales de prueba reiniciadas; contraseña fuera del repo en temp.
- Backend local activo en `http://127.0.0.1:8088`.
- Frontend local activo en `http://127.0.0.1:5174` (5173 ocupado por otro proyecto).

### Pruebas ejecutadas
- `shared`: `go test ./...` OK.
- `server`: `go vet ./...` y `go test ./...` OK.
- `agent`: `go vet ./...` y `go test ./...` OK.
- `system`: `npx vitest run` -> 11 archivos, 20 pruebas OK.
- `system`: `npm run build` OK.
- Cross-compile agente linux/amd64 y linux/arm64 OK.

### Pendientes críticos
1. Acceso/verificación real a `pve` y `vm100`; inventariar despliegue actual en VM100 (`ozyshield-server` puerto 7823, PostgreSQL, Coolify).
2. `node_tokens` vacío y nodos actuales son `simulator`: no hay agente real ejecutando acciones.
3. Falta API/UI de tokens de nodo y flujo de instalación real (binarios/allowlist).
4. Allowlists reales en `dry_run`; pasar a `enforce` solo tras pruebas.
5. FCM servidor sin service account y 0 tokens FCM; agregar permiso Android `POST_NOTIFICATIONS` y manejo en segundo plano.
6. Android SDK ausente (`ANDROID_HOME`/`local.properties`); sin APK debug construida ni firma release.
7. Autopilot persistente y suite E2E real aún por implementar.
8. Proxmox/Coolify completo y watcher continuo de logs de contenedores aún parciales.

## Próximos pasos inmediatos
1. Conectar a `pve` / `vm100` (preferir archivo de credenciales local fuera del repo o llave SSH temporal).
2. Inventario read-only de VM100: contenedores, variables (solo nombres), volúmenes, puertos, agentes, Coolify, proxy Docker.
3. Crear plan de despliegue staging/actualización sin romper producción actual.
4. Implementar P0: tokens de nodo + instalador + binarios + sync servidor.
5. Desplegar agente real y ejecutar E2E de `docker.start/restart/stop` con contenedor canario y HITL.
6. Configurar FCM y construir APK debug.
7. Implementar autopilot `opencode run` + reviewer + suite E2E + gates anti-trampa.

## Inventario real VM100 (2026-12-22)
- Acceso SSH root por llave temporal en `C:\Users\Lenovo\AppData\Local\Temp\opencode\ozy_vm100_ed25519` (quitar de `authorized_keys` al finalizar pruebas).
- VM100 `ubuntu-geofal` accesible en LAN `192.168.18.250`; Tailscale `Logged out`.
- Docker activo; Coolify `4.7.13` gestiona la aplicación de producción.
- Contenedor producción real: `ozyshield-server-c4400gksso0kk80kswocg040-205840931162` (puerto `7823->8080`, imagen commit viejo `a5c1382`).
- DB producción: `ozyshield-db-c4400gksso0kk80kswocg040-205840932774` (`postgres:15-alpine`, puerto `5432` expuesto en `0.0.0.0`, volumen `c4400gksso0kk80kswocg040_pgdata`).
- La DB de producción no tiene tablas (`\dt` vacío); el servidor viejo no está usando el esquema actual.
- `/v1/health` y `/` en el servidor viejo (puerto 7823) devuelven 404; el código desplegado es antiguo (junio 2026) y no corresponde a la rama local actual.
- No existen `/usr/local/bin/ozyagent`, `/usr/local/bin/ozy-exec` ni `/etc/ozyshield` en VM100.
- No existe `ozy-docker-proxy`; faltan agentes reales y proxy Docker.
- Directorio Coolify: `/data/coolify/applications/c4400gksso0kk80kswocg040` con compose generado; app Coolify id `65`, repo `keviskibidi33-png/oshield`, branch `main`, `docker-compose.yml`.
- Repo local: `origin` = `Xangel0s/ozyshield`; rama actual `feat/hitl-remediation`; `geofal/main` (`keviskibidi33-png/oshield`) divergió 14 commits (junio 2026). `gh` autenticado con permisos admin sobre `keviskibidi33-png/oshield`.
- Cambios locales sin commitear: ~70 archivos (avances HITL/AI/chat/planes/docker.stop/E2E base). Próximo paso: commit + estrategia de despliegue sin perder datos (DB producción vacía).

## Notas de entorno
- Windows, workspace `C:\Users\Lenovo\Documents\ozyshield`.
- Tailscale local ve `pve` en `100.86.96.123`; `vm100` no aparece (Tailscale logged out).
- `pve` responde SSH 22 y Web/API 8006; `8443` break-glass cerrado.
- `vm100` LAN `192.168.18.250`; usuario `sysadmin`; acceso vía LAN o salto `pve` (SSH a pve puede tardar ~165s por systemd).
- Coolify en VM100 puerto 8000; OzyShield actual en contenedor `ozyshield-server` puerto 7823.
