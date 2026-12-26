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

## Hitos logrados (2026-12-23)
- Producción re-desplegada vía Coolify app 65 desde rama `feat/hitl-remediation` (repo `keviskibidi33-png/oshield`), servidor y DB nuevos.
- Producción accesible en LAN: `http://192.168.18.250:7823` (API `/v1` + dashboard web en `/`).
- Migraciones goose 0001–0004 ejecutadas en PostgreSQL de producción.
- Credenciales owner de producción reiniciadas; archivo local temporal: `C:\Users\Lenovo\AppData\Local\Temp\opencode\ozyshield_prod_credentials.txt` (no en repo).
- API de tokens de nodo implementada (`POST /v1/nodes/{id}/token`), instalador remoto autenticado y artefactos (`/v1/agent/install.sh`, `/v1/agent/artifacts/{name}`).
- Agente real `ozyagent 0.2.0` instalado y activo en `vm100` vía instalador remoto; `ozy-exec` instalado; allowlist local en `/etc/ozyshield/allowlist.yaml`.
- `ozy-docker-proxy` corregido (se eliminó `read_only` incompatible con haproxy) y activo en `127.0.0.1:2375`.
- Contenedor canario `ozy-canary` creado para E2E real.
- Dispositivo E2E enrolado con TOTP + ECDSA P-256; llave pública fijada en `/etc/ozyshield/trusted_devices.d/` en VM100. Estado/llave privada temporal en `C:\Users\Lenovo\AppData\Local\Temp\opencode\ozyshield_e2e_state.json` (no en repo).
- E2E reales completados contra producción:
  - `docker.start` en `dry_run` (aprobación HITL firmada) → acción `completed`, incidente `resolved`.
  - `docker.start` real en `enforce` → contenedor arrancó (`Running=true`), `exit_code=0`, incidente `resolved`.
  - `docker.restart` real → contenedor reiniciado, `exit_code=0`, incidente `resolved` (detectado warning de flag deprecado `--time`, corregido a `-t`).
  - `docker.stop` real → contenedor detenido (`Running=false`, estado `exited`), `exit_code=0`, incidente `resolved`.
  - `docker.start` real de restauración → contenedor activo de nuevo.
- Script E2E HITL base añadido en `scripts/e2e/hitl_flow.py` (login, TOTP, enrolamiento dispositivo, firma ECDSA, aprobación, polling de acción).
- Pendiente de corregir/desplegar: heartbeat ahora reporta `mode` de allowlist (`dry_run`/`enforce`) en lugar de `docker`/`pve` (cambio local aún por commit/rebuild/deploy); flags de ejecución `-t` requieren redeploy de artefactos y reinstalar agente o actualizar binarios.
- Pendiente de verificación: E2E UI navegador contra producción, APK debug/release, FCM completo, Proxmox/pve, Coolify funcional ampliado, autopilot persistente.

## Segunda iteración (2026-12-23, UTC)
- Desplegada revisión con heartbeat `mode` real (`enforce` visible en API), flags Docker `-t 30` (sin warning de deprecación) y scripts E2E.
- Agente reinstalado desde el servidor actualizado; nodo `vm100` reporta `mode=enforce`, `agent_version=0.2.0`, heartbeat al día.
- E2E final real repetido sobre `ozy-canary`:
  - `docker.stop` → `completed`, salida `ozy-canary` sin warnings, contenedor `exited`.
  - `docker.start` → `completed`, contenedor `running`.
  - `docker.restart` → `completed`, contenedor `running`, sin warnings.
  - Logs del servidor durante la prueba: 0 WARN/ERROR. Logs del agente: 0 WARN/ERROR después de la reinstalación.
- UI de producción validada con Playwright/Chrome como usuario:
  - Login real en `http://192.168.18.250:7823/login`.
  - Dashboard y `/logs` cargados, sin errores de consola.
  - Móvil `390x844`: `scrollWidth=390` sin overflow horizontal.
- Android:
  - `AndroidManifest.xml` ahora declara `POST_NOTIFICATIONS`.
  - FCM servidor/dead-man ahora incluye bloque `notification` genérico sin contenido sensible, además de `data {type,id}`.
  - `npm run build` + `npx cap sync android` ejecutados.
  - Sigue bloqueado construir APK: no hay Android SDK (`ANDROID_HOME`/`local.properties` ausentes) ni keystore release.
- FCM servidor sigue sin service account (`FCM_SERVICE_ACCOUNT_FILE`/`FCM_SERVICE_ACCOUNT_JSON`); 0 tokens FCM registrados.
- `pve` aún sin agente/breakglass; VM100 Tailscale sigue logged out (acceso LAN `192.168.18.250:7823` funciona).
- Incidencias ruidosas de syslog: el tailer de texto clasifica warnings de `dockerd` con campo `error=` como críticos; pendiente filtrar severidad real/ruido de healthchecks.
- Archivos temporales locales con secretos (no en repo): credenciales prod, token Coolify, llave SSH temporal, estado dispositivo E2E. Rotar/eliminar al finalizar pruebas; quitar llave pública temporal de `authorized_keys` de VM100.

## Estado final de esta sesión (2026-12-23 ~13:28 UTC)
- Commit desplegado en producción: `80f1407` (rama `feat/hitl-remediation` en `keviskibidi33-png/oshield`).
- Producción operativa: `http://192.168.18.250:7823` (`/v1/health` 200, dashboard 200).
- `vm100` real: `mode=enforce`, `agent_version=0.2.0`, heartbeat al día; `ozy-canary` running; `ozy-docker-proxy` running.
- Tras último despliegue: sin WARN/ERROR en logs del servidor ni del agente una vez reconectado (13:28:40+).
- E2E HITL reales verificados: `docker.start`, `docker.stop`, `docker.restart` con firma ECDSA + TOTP, verificación posterior, salida real de Docker (`-t 30`), incidentes `resolved` y auditoría.
- E2E UI de producción verificado en escritorio y móvil (`390x844`, sin overflow, sin errores de consola).
- Bloqueantes restantes para APK:
  1. Instalar Android SDK/CMD tools en el equipo (no existe `ANDROID_HOME` ni `local.properties`).
  2. Configurar `FCM_SERVICE_ACCOUNT_FILE`/`FCM_SERVICE_ACCOUNT_JSON` en servidor (falta service account; 0 tokens FCM).
  3. Definir keystore/alias para APK release firmada; para debug solo hace falta SDK.
  4. Tailscale de VM100 sigue logged out (para APK fuera de LAN, ejecutar `sudo tailscale up` y configurar acceso HTTPS/Tailscale Serve o URL de producción accesible).
- Pendientes funcionales sugeridos: agente en `pve`/breakglass, evitar incidentes ruidosos de healthcheck dockerd en syslog, ampliar integración Coolify/Proxmox y autopilot persistente con reviewer/subagentes.
- Recordatorio seguridad: rotar contraseñas de `pve`, VM100, owner y Coolify expuestas en conversación; eliminar llave temporal `ozyshield-autopilot-temp` de `authorized_keys` de VM100 al terminar; borrar archivos temporales locales con credenciales.

## Cierre de sesión: PVE real y limpieza (2026-12-23)
- Agente real también instalado en el hipervisor Proxmox `pve` (`192.168.18.240`, Proxmox 9.3.1) mediante instalador remoto autenticado:
  - Nodo `pve` registrado: `agent_version=0.2.0`, `mode=dry_run`, heartbeat real.
  - Servicios PVE detectados activos: `pveproxy`, `pvedaemon`, `pvestatd`.
  - `ozyagent` sin privilegios con regla `sudoers` limitada a `qm status *`; watcher PVE lee `qm status` correctamente.
  - Inventario real de PVE: VM `100` (Ubuntu-Server, running) y CT `101` (`pbs`, running). Solo VM 100 está permitida en `deploy/pve/allowlist.yaml`.
- Producción ahora tiene dos nodos reales: `vm100` (`ubuntu-geofal`, Docker/Coolify, enforce) y `pve` (hipervisor Proxmox, dry_run).
- Panel Coolify: `http://192.168.18.250:8000/login`; credenciales de administrador reiniciadas en `C:\Users\Lenovo\AppData\Local\Temp\opencode\coolify_credentials.txt` (fuera del repo). App OzyShield id 65, proyecto `programas`, rama `feat/hitl-remediation`.
- Producción OzyShield: `http://192.168.18.250:7823`; credenciales owner en `C:\Users\Lenovo\AppData\Local\Temp\opencode\ozyshield_prod_credentials.txt` (fuera del repo).
- `shield.geofal.com.pe` resuelve a `38.253.180.213`, pero no se alcanzó desde la red de pruebas y VM100 sigue con Tailscale `Logged out`; el acceso validado hoy es por LAN `192.168.18.250:7823`.
- Limpieza de incidentes:
  - Producción: eliminados 24 incidentes de pruebas E2E (`ozy-canary`) y ruido de healthchecks `dockerd`; queda 1 incidente real de log de sistema (`dockerd copy stream failed` 04:16 UTC). Contenedor de prueba `ozy-canary` eliminado.
  - Base local de pruebas: eliminados todos los incidentes mock (`inc_sim_*`, `inc_offline_*`); quedan 0.
- Incidentes reales ahora se generan solo desde agentes reales; ya no hay nodos `simulator` en producción.
- Pendiente de seguridad/operación: rotar credenciales expuestas, limpiar llaves temporales, decidir si se monitorea CT 101, implementar investigación read-only adicional (cron/timers/Proxmox API) y APK/FCM.

## Verificación del incidente `copy stream failed` (2026-12-23)
- Confirmado en VM100: la línea exacta existe en `/var/log/syslog` y `journalctl _COMM=dockerd`:
  `2026-12-23T04:16:22.257007+00:00 ubuntu-geofal dockerd[989]: ... level=error msg="copy stream failed" error="reading from a closed fifo" stream=stderr`.
- No es un incidente mock ni un fallo de contenedor: al mismo segundo aparecen errores adyacentes de `docker exec` intentando ejecutar `ss` y `netstat` en contenedores donde no existen; al cerrarse esos exec temporales, dockerd registra `copy stream failed`.
- Agente ajustado para ignorar ruido estructurado `level=warning`/healthcheck/fsverity; el incidente real de nivel `error` se conserva.
- Chat: implementada restauración de la conversación activa desde PostgreSQL (`ozyshield_chat_session_id` en localStorage); el historial ya estaba persistido en backend pero la UI iniciaba vacía. 21 pruebas frontend pasan.
- Pendiente/discutido: memoria de largo plazo y workspace de investigación por incidente/nodo (no implementado aún); recomendación: nativo en Go/PostgreSQL, no LangChain.

## Acceso LAN, credenciales y APK (2026-12-23 tarde)
- Red VM100: IP LAN estática configurada en `/etc/netplan/50-cloud-init.yaml` (`dhcp4: false`, `192.168.18.250/24`, gateway `192.168.18.1`). No cambia al reiniciar.
- PVE: VM 100 tiene `onboot: 1`; arranca con el host.
- Login owner producción reiniciado de nuevo; TOTP y dispositivo de prueba anteriores reseteados para permitir enrolar el teléfono real.
  - Credenciales actuales guardadas en `C:\Users\Lenovo\Desktop\OzyShield_Acceso.txt` y `C:\Users\Lenovo\Documents\OzyShield_Acceso.txt` (fuera del repo).
  - Email owner: `ozy@gmail.com`.
  - Backend/frontend local de pruebas detenidos para evitar confusión con producción.
- Se descargó Android SDK command-line tools en `C:\Users\Lenovo\AppData\Local\Android\Sdk`.
  - Instalados: `platform-tools`, `platforms/android-37.0`, `build-tools/37.0.0`.
  - `system/android/local.properties` apunta al SDK.
  - Build Gradle debug en ejecución; resultado pendiente en esta bitácora.
- Coolify NO se elimina: aloja otras apps y el proxy del servidor. OzyShield ya está accesible directo por LAN en `http://192.168.18.250:7823`; Coolify solo se requiere para redeploy/gestión.
- FCM pendiente de service account (ver notas de respuesta).

## APK debug LAN construida (2026-12-23)
- Android SDK instalado en `C:\Users\Lenovo\AppData\Local\Android\Sdk` (`platform-tools`, `platforms/android-37.0`, `build-tools/37.0.0`).
- APK debug compilada con `VITE_API_BASE_URL=http://192.168.18.250:7823/v1` y manifiesto debug con `usesCleartextTraffic=true` solo para pruebas LAN.
- APK disponible en `C:\Users\Lenovo\Desktop\OzyShield-debug.apk` (~32 MB).
- Verificado que el bundle JS dentro del APK contiene la URL LAN `192.168.18.250:7823`.
- La APK release de producción deberá compilarse sin cleartext y con HTTPS/Tailscale y keystore de firma.
- IP LAN VM100 es estática (`/etc/netplan/50-cloud-init.yaml`, `dhcp4: false`, `192.168.18.250/24`) y VM100 tiene `onboot: 1`: no cambia al reiniciar.
- Credenciales owner actuales: ver `C:\Users\Lenovo\Desktop\OzyShield_Acceso.txt`; TOTP/dispositivos de prueba reseteados para enrolar el teléfono real.
- Pendiente FCM: falta service account Firebase del proyecto `ozyshield-geofal` en servidor (`FCM_SERVICE_ACCOUNT_FILE` o `FCM_SERVICE_ACCOUNT_JSON`). `google-services.json` cliente ya está en `system/android/app/`.

## FCM configurado (2026-12-23)
- Service account `ozyshield-fcm-sender` del proyecto `ozyshield-geofal` validado con OAuth (`firebase.messaging` scope); JSON guardado en VM100 en `/data/ozyshield/secrets/fcm-service-account.json` (0600, fuera del repo).
- `docker-compose.yml` monta el JSON read-only en `/app/secrets/fcm-service-account.json` y define `FCM_SERVICE_ACCOUNT_FILE`.
- Desplegado en producción (commit `8ff02eb`); contenedor confirma variable y archivo montado; sin warnings de FCM al iniciar.
- Pendiente: instalar APK debug en teléfono físico (no hay dispositivo ADB conectado), iniciar sesión, aceptar notificaciones y verificar que `fcm_tokens` > 0 y llegue push real.

## Nuevo diseño integrado (2026-12-23)
- Integrado el rediseño `OzyShield-Interface-Redesign` en `system/src`, `public/images`, estilos y configuración Tailwind/PostCSS.
- Eliminados por completo `demoMode`, `demoApi`, `demoFixtures`, textos/badges demo y el acceso demo: la UI usa exclusivamente la API real `/v1`.
- Conservados: `OzyDeviceKey` (Keystore + biometría), flujo HITL con TOTP, allowlist, chat persistente con historial de sesiones, actividad y cancelación de acciones, enrolamiento, FCM, tema claro/oscuro/sistema, ES/EN y política cero emojis.
- Nuevas vistas incluidas: login con imagen Andes, dashboard limpio, nodos, incidentes, aprobaciones dedicadas, administración/auditoría, equipos, ajustes IA/dispositivos/servidor, chat lateral y móvil.
- Validación: `npx vitest run` -> 19 archivos, 47 pruebas OK; build Vite OK; Playwright contra producción sin errores de consola y sin overflow a 390px (nuevo login/dashboard/aprobaciones verificados).
- Desplegado en producción (commit `159ff24`); APK debug reconstruida con el nuevo diseño y URL LAN `http://192.168.18.250:7823/v1`, copiada a `C:\Users\Lenovo\Desktop\OzyShield-debug.apk`.
- `main` oficial actualizado con el rediseño.

## Telemetría de solo lectura y alcance del chat IA (2026-12-23)
- Agente `0.3.0` agrega telemetría de solo lectura en cada heartbeat (`POST /v1/agent/heartbeat` → `nodes.telemetry`, migración `0005_nodes_telemetry.sql`):
  - CPU (uso y load 1/5/15), memoria y swap, uptime, kernel, hostname.
  - Discos configurados (`OZY_DISK_PATHS`) con uso y porcentaje.
  - Temperaturas desde `/sys/class/thermal` y `/sys/class/hwmon` (sin escritura ni privilegios; se descartan sensores AUXTIN/calibración/valores <=0).
  - Estado `systemd` y unidades fallidas (`systemctl is-system-running`, `systemctl --failed`).
- Servidor normaliza y acota la telemetría (`db.NormalizeNodeTelemetry`) antes de persistir o exponer; `GET /v1/nodes` incluye `telemetry`; el snapshot de IA la incorpora (límite 16 KiB).
- UI de nodo (`/nodes/:id`) muestra sección `Telemetría de solo lectura`: CPU/load, memoria/swap, temperatura (top 5 sensores), uptime/kernel/systemd, discos y unidades fallidas. Validado en escritorio y móvil `390x844` sin overflow ni errores de consola.
- Chat IA acotado por intención: preguntas simples de telemetría o estado responden datos directos sin `incident_feedback` ni `proposed_actions`; solo consultas de incidente/diagnóstico/remediación o el briefing explícito de salud incluyen plan. Probado en producción:
  - “¿Qué temperatura tiene el servidor?” → respuesta directa con 48 °C (Package id 0, PVE), `incident_feedback=0`, `proposals=0`.
  - “¿Qué problema hay? Dame el diagnóstico y plan” → `incident_feedback=1` (incidente real `copy stream failed`, manual_only, sin propuesta automática).
- Agentes reales actualizados en VM100 (`vm100`, enforce) y PVE (`pve`, dry_run) a `agent_version=0.3.0`; telemetría real recibida:
  - `vm100`: CPU ~12.9%, RAM ~51.6%, discos `/` y `/var/lib/docker` ~71.8%, systemd running, sin sensores térmicos (VM).
  - `pve`: CPU ~4.7%, RAM ~83.4%, disco `/` 1.2%, temperatura máxima ~49 °C (Package id 0), 24 sensores útiles, systemd running.
- Pruebas: `agent go test ./...` OK; `server go test ./...` OK; `system npx vitest run` 19 archivos/47 pruebas OK; builds Vite/Android OK; 0 WARN/ERROR recientes en servidor y agentes.
- Commits desplegados en `main` y `feat/hitl-remediation`: `3d0d148` (telemetría + alcance chat) y `f7a6113` (filtro de sensores térmicos y UI compacta). APK debug actualizada en `C:\Users\Lenovo\Desktop\OzyShield-debug.apk` (~32.3 MB, bundle con URL LAN y sección de telemetría).
- Pendientes: entorno Laboratorio aislado (puerto/BD/agentes propios) aún no creado; el chat de producción sigue usando el modelo `deepseek-v4.1-flash` con solo lectura.

## Remediación verificada, runbooks y hardening (2026-12-23)
- Planes con verificación determinista (`incident.verification` y `feedback.verification`): catálogo define la prueba esperada por acción (contenedor running/healthy, disco reducido, systemd active, VM running).
- Agente `0.4.0`:
  - Verificación real post-limpieza de disco (`docker.image_prune`, `logs.journal_vacuum`, `logs.docker_truncate`) comparando uso antes/después; falla si no libera espacio o baja del umbral.
  - Colector Proxmox de solo lectura vía token `PVEAuditor` local (`ozyshield-audit@pve!readonly`, archivo `0640 root:ozyagent`, CA en `/etc/ozyshield/pve-root-ca.pem`).
  - Telemetría PVE: versión, nodo, VMs/CT (ID, nombre, tipo, estado) y storage (estado, uso/%).
- Chat: comando explícito `corrige/arregla/soluciona/fix` garantiza propuesta HITL validada si hay incidente activo con acción permitida; sigue sin ejecutar nada sin firma.
- UI: nodo PVE muestra inventario de VMs/CT y almacenamiento; aprobaciones e incidentes muestran la prueba de éxito esperada; chat muestra la verificación por incidente.
- Seguridad:
  - Middleware de cabeceras (`nosniff`, `X-Frame-Options DENY`, `Referrer-Policy`, `Permissions-Policy`, CSP en SPA, `Cache-Control: no-store` en API, HSTS/COOP solo HTTPS).
  - Preparación Cloudflare en `deploy/cloudflare/` (Tunnel, ingress solo OzyShield, compose y guía WAF/Access/rate limit); pendiente de token/dominio para activar en Cloudflare.
- Documentación real versionada en `docs/runbooks/` (Proxmox, Ubuntu, Docker, PostgreSQL, Coolify, Tailscale, Cloudflare, incident-response) y API autenticada `GET /v1/runbooks` + `GET /v1/runbooks/{slug}`; el chat cita runbooks relevantes en `<REFERENCE_RUNBOOKS>`.
- Producción verificada: `pve` reporta `0.4.0` con PVE 9.3.1, VM 100 `Ubuntu-Server` running, CT 101 `pbs` running y storages `PBS-Local/local-zfs/local`; `vm100` en `0.4.0`; `GET /v1/runbooks` devuelve 8 runbooks; cabeceras CSP activas; UI `/nodes/pve` valida escritorio/móvil `390x844` sin overflow.
- Pruebas: `agent go test ./...`, `server go test ./...`, `shared go test ./...`, `system vitest` 19 archivos/47 pruebas, build Vite OK.
- Commits desplegados: `9ff8313` (remediación verificada + PVE + runbooks + hardening) y `fe14af7` (cabeceras en SPA); pendiente commit final de ajuste HSTS/COOP solo HTTPS y bitácora.
- APK debug actualizada en `C:\Users\Lenovo\Desktop\OzyShield-debug.apk` (~32.3 MB, bundle con URL LAN, inventario PVE y verificación de plan).
- Pendiente externo: token de Cloudflare Tunnel + configurar WAF/Access/rate limit en el dashboard; el software ya está preparado para HTTPS detrás de Cloudflare.

## Chat ampliado, Docker/Compose y UI de conversaciones (2026-12-23)
- Agente `0.5.0`: colector Docker de solo lectura vía socket-proxy (`/containers/json?all=1`) con contenedores, estado, salud, imagen y etiquetas Compose (`project`/`service`), acotado y sanitizado; inventario disponible en snapshot IA.
- Producción `vm100` reporta 44 contenedores y 16 proyectos Compose (incluye `ozymem-partnet` con `ozymem-server`, `ozymem-memgraph`, `ozymem-memgraph-lab` y el contenedor `created` de despliegue previo). El chat responde consultas por proyecto/servidor con datos reales y sin plan de incidente cuando es solo consulta de estado.
- Chat lateral rediseñado:
  - Columna izquierda de conversaciones tipo Antigravity con botón de nueva conversación, lista con activo/eliminar y contador.
  - En móvil la columna se abre como panel superpuesto y se cierra al seleccionar.
  - El chat se puede colapsar desde la cabecera/XP o el icono del topbar; se agregó asa de redimensionado (ratón/táctil/teclado) con ancho persistido en `ozyshield_chat_width` (380–960 px, por defecto 660 px).
- Verificación producción:
  - `GET /nodes` devuelve `agent_version=0.5.0` y Docker en `vm100`; `pve` mantiene inventario PVE.
  - Consulta “¿Cómo está el servidor?” responde con métricas y Docker/PVE reales vía `deepseek-v4.1-flash`.
  - Consulta “¿Cómo está el proyecto ozymem?” detalla los 4 contenedores y su estado.
  - Playwright escritorio: historial visible, colapsable, ancho 660→724 px y guardado; 0 errores de consola.
  - Playwright móvil `390x844`: columna oculta inicialmente, apertura superpuesta funciona, sin overflow y 0 errores.
  - APK debug actualizada en `C:\Users\Lenovo\Desktop\OzyShield-debug.apk` (~32.3 MB).
- Commit desplegado: `545ff1f` en `main` y `feat/hitl-remediation`.

## Automatizaciones programadas y chat con referencias visuales (2026-12-23)
- Chat:
  - Recomendaciones preventivas ahora son un `<details>` colapsado por defecto con contador; solo los planes de incidente real quedan visibles.
  - Respuesta estructurada incluye `referenced_nodes` (chips clicables a `/nodes/:id`) y `audit_highlights` (tarjeta compacta de auditoría reciente) validados contra el snapshot y persistidos en `chat_messages.snapshot_meta`.
- Módulo **Automatizaciones** (owner):
  - Migración `0006_automations.sql`: tablas `automations` y `automation_runs`.
  - CRUD `/v1/automations`, ejecución manual `/v1/automations/{id}/run`, historial `/v1/automations/{id}/runs`.
  - Scheduler en Go cada 30s con claim atómico (`next_run_at`) y cron de 5 campos con zona horaria.
  - Ejecuciones de solo lectura con snapshot real + runbooks; no ejecutan remediaciones ni HITL; guardan informe, resumen, hallazgos y errores.
  - UI `/automations` con tarjetas, próxima/última ejecución, activar/pausar, ejecutar ahora, editar, eliminar, modal de creación (diaria/semanal/hora/cron), visor de informe e historial; accesos en nav superior e inferior (owner).
  - Notificación push FCM (`automation`) y correo SMTP opcional vía `OZY_SMTP_HOST/PORT/USER/PASS/FROM`; si SMTP falta, el informe queda en UI.
  - Timeout IA ampliado a 50s y `WriteTimeout` a 65s para informes largos.
- Verificación producción:
  - Automatización de prueba creada, ejecutada (informe IA real de ~7 KB, hallazgos y críticos), historial consultado y eliminada.
  - Playwright escritorio: `/automations` renderiza tarjeta/modal; chat muestra chips `pve`/`vm100`, tarjeta de auditoría reciente y `Recomendaciones preventivas (5)` colapsada que se expande al clic; 0 errores de consola.
  - Playwright móvil `390x844`: `/automations` y nav inferior owner sin overflow.
  - `server go test ./...` OK (incluye tests de cron, scheduler y API de automatizaciones); `system vitest` 19 archivos/47 pruebas OK; build Vite OK.
- Commits desplegados: `68c5f90` (módulo + UI + chat) y `b558624` (timeout IA). Runbook nuevo: `docs/runbooks/automations.md`.
- Pendiente siguiente fase: inventario de paquetes/imágenes + OSV.dev/Trivy para vulnerabilidades reales y plantillas de auditoría de dependencias.

## UI navegable y acceso a inventario completo (2026-12-23)
- Dashboard:
  - KPI cards clicables: Nodos/Salud → `/nodes`, Incidentes/Resueltos → `/logs`.
  - Flota en vivo con iconos de equipo (`dns` para PVE, `computer` para VM, `developer_board` genérico), icono `memory` con vCPU y modo.
- Nodo:
  - Servicios monitoreados clicables con modal de detalle; `docker` muestra proyectos/contendores agrupados y el resto muestra contenedores relacionados o estado del guest PVE.
  - Nueva sección `Aplicaciones y contenedores`: proyectos Docker/Compose con nombre amigable (OzyShield, Supabase, Ozymem, Coolify, GlitchTip, PocketBase, Garage, etc.) y tarjetas clicables con detalle de contenedores (imagen, estado/salud, proyecto, servicio y puertos).
  - Invitados PVE (`VM/CT`) clicables con modal de detalle (ID, tipo, estado, vCPU, RAM máxima, disco máximo) y enlace al nodo correspondiente si existe.
  - Agente `0.6.0` agrega puertos Docker al inventario de solo lectura.
- Login:
  - `LoginView` ahora distingue `429` y muestra “Demasiados intentos de inicio de sesión…” en lugar de “servidor no disponible”.
  - Auditoría revisada: no había fallos recientes contra la cuenta owner; los fallos registrados eran contra `asasd@cmr.com`. El owner válido es `ozy@gmail.com` (no `sistemas@geofal.com.pe`, que es la cuenta de Cloudflare).
- Verificación: Playwright 1366×900 y 390×844 sin overflow ni errores de consola; KPI navega a `/nodes`; modal de servicio Docker, modal de proyecto con imagen/puertos y modal de invitado PVE renderizan; 17 proyectos/44 contenedores en `vm100`. APK debug actualizada. Commits `db92242`, `cf17b11` y el de esta corrección de login.

## UI pulida, notificaciones toast, filas anuladas y etiquetas Coolify (2026-12-23)
- KPI cards agregadas con hover más claro (`hover:bg-surface-container-high/80`) y transición.
- Alertas de estado en Incidentes y Automatizaciones ahora son **toasts flotantes** auto-dismiss (`Toast.jsx`) en lugar de cuadros fijos.
- Logs: filas `annulled/rejected/cancelled` atenuadas (`opacity-55`, hover `opacity-80`) para diferenciarlas visualmente.
- Agente `0.7.0`: inventario Docker incluye etiquetas Coolify (`coolify.resourceName`, `coolify.projectName`, `coolify.serviceName`) y puertos.
- UI de nodo usa el nombre de recurso Coolify como nombre amigable del proyecto (`api-camp-crm`, `crm-core-camp`, `geofal-crm-core`, `api-crm-geofal`, `glitchtip-...`, etc.) y muestra detalles de Coolify en el modal de contenedor.
- Chat: snapshot y matching incluyen recursos Coolify; verificado en producción que responde con los 44 contenedores, recursos Coolify y apps (`crm-core-camp`, `api-camp-crm`, etc.). Sobre “crm-camp”: no existe un contenedor con ese nombre literal; los contenedores reales tienen UUID/nombre de recurso Coolify (`crm-core-camp`, `api-camp-crm`, `bucket-crm-camp`, `db-campo-crm`).
- Verificación Playwright: `/nodes/vm100` muestra etiquetas Coolify, `/logs` con 2 filas atenuadas, 0 errores de consola. APK debug actualizada. Commit `fe6f5bd` desplegado.

## Integración Coolify, chat formateado y hover KPI (2026-12-23)
- Hover KPI corregido: `.dashboard-metric { background: transparent !important }` sobrescribía Tailwind; se agregó regla explícita `button.dashboard-metric:hover/focus-visible` con `surface-container-high/.85`. Verificado por Playwright (`transparent` → `rgba(218,227,218,0.85)`).
- Chat con formato estructurado (`FormattedMessage.jsx`): renderiza encabezados, listas con guiones, listas numeradas, párrafos cortos, negritas y código; divide párrafos largos en bloques legibles. Prompt actualizado para pedir secciones cortas y listas.
- Integración Coolify de solo lectura:
  - `internal/coolify` consulta `GET /api/v1/applications` con token montado read-only en `/app/secrets/coolify-api-token`; variables `OZY_COOLIFY_API_URL`/`OZY_COOLIFY_API_TOKEN_FILE`.
  - Chat y automatizaciones reciben `<COOLIFY_APPS>` con apps, estado, build_pack, FQDN, `updated_at`, `last_online_at` y `container_present`.
  - Verificado: consulta “¿El contenedor ozydb está funcionando o hubo una caída?” responde claro: app Coolify `Ozydb` en `exited:unhealthy`, sin contenedor; `ozyshield-db` sigue running/healthy.
  - Las etiquetas Coolify (`coolify.resourceName`, `projectName`, `serviceName`) del agente ya exponen apps como `api-camp-crm`, `crm-core-camp`, `geofal-crm-core`, `api-crm-geofal`.
- Logs: filas anuladas/rechazadas atenuadas; notificaciones de estado ahora son toasts flotantes.
- Verificación: `server go test ./...` OK (incluye tests `internal/coolify`), `agent go test ./...` OK, `system vitest` 19/47 OK, build Vite/Android OK. Playwright: hover KPI cambia, chat Coolify responde con `exited:unhealthy`, respuesta formateada en 7 bloques, 0 errores de consola.
- Commit desplegado: `7a21820`. APK debug actualizada. Pendiente: logs completos de build/deploy de Coolify (la API usada entrega estado/fechas; el detalle histórico está en Coolify).

## Historial de actividad y atribución de comandos (2026-12-24)
- Agente `0.8.0` incorpora colector de solo lectura `internal/telemetry/activity`:
  - Consulta `journalctl --since "7 days ago"` filtrado por `sudo`, `su`, `sshd` y `sshd-session` (hasta 1200 líneas, timeout 4 s) con fallback a `/var/log/auth.log` o `/var/log/secure` (tail 512 KiB).
  - Extrae usuario, usuario objetivo, comando ejecutado, tipo, resultado, TTY, directorio de trabajo, origen y timestamp.
  - Sanitiza secretos/tokens en comandos con `filter.Sanitize` y acota el payload a 80 eventos y el caché a 60 s. Configurable con `OZY_ACTIVITY_SINCE` (por defecto `7 days ago`).
- Servidor:
  - Migración `0007_activity_events.sql`: tabla `node_activity_events` con deduplicación por `(node_id, event_key)` e índices por fecha, nodo y usuario.
  - `POST /v1/agent/heartbeat` normaliza la telemetría y persiste el historial; `GET /v1/activity` (autenticado) expone filtros `node_id`, `user`, `q`, `kind` y `limit` (máx. 200).
  - El snapshot de IA (`recent_activity`) incluye hasta 30 eventos sanitizados; el prompt exige atribuir comandos/sesiones solo con datos registrados.
- UI:
  - `/nodes/:id` muestra la sección `Actividad reciente del sistema` con tabla en escritorio y tarjetas en móvil, usuarios objetivo, comando, resultado y origen; i18n ES/EN actualizado.
- Verificación en producción (commit `ce0e8be`, agentes `0.8.0` en `vm100` y `pve`):
  - Ambos nodos reportan `activity.source=journalctl`, `since=7 days ago`, 80 eventos.
  - `GET /v1/activity` devolvió eventos reales de `sudo` (p. ej. `ozyagent -> root /usr/sbin/qm status 100`), sesiones `su`, logins SSH aceptados/fallidos y comandos históricos de `sysadmin` del 23/12.
  - Prueba de chat real: respondió con usuario `sysadmin`, comando vía `sudo`, resultado y fecha/hora desde el historial persistido, sin propuestas de remediación.
  - `agent go test ./...`, `server go test ./...` (incluye test de filtros `/v1/activity`), `system vitest` 19 archivos/47 pruebas y build Vite OK.

## Calidad de incidentes, reportes e UI (2026-12-26)
- Diagnóstico del ruido en producción:
  - La ruta legada `POST /v1/telemetry` guardaba cada línea de `/var/log/syslog` como incidente nuevo sin huella ni deduplicación.
  - El filtro del agente sólo reconocía `level=warning/info/debug`; dejaba pasar `qemu-ga: info`, avisos JSON de `ozyagent` y errores transitorios de `dockerd` (DNS del resolver, `http2 preface`, buildkit deadline, EOF de eventos, copy stream).
  - `sin huella` impedía agrupar repeticiones; la UI mostraba 12+ incidentes críticos falsos y el reporte los repetía.
  - El incidente PVE `vm_down` del 23/12 provino de un timeout de sondeo de 3 s (`signal: killed`) y quedó abierto aunque la VM 100 ya estaba `running`; el diagnóstico anterior especulaba OOM sin evidencia.
- Agente `0.9.0`:
  - Paquete compartido `shared/logsig`: clasifica ruido conocido y errores accionables; genera firmas estables para agrupar eventos equivalentes.
  - `PVEWatcher` usa timeout de 10 s y 3 intentos antes de emitir `pve_probe_failed` (solo lectura, sin proponer `vm_start`); `vm_down` solo se emite si `qm status` responde que no está running.
- Servidor:
  - `POST /v1/telemetry` ignora ruido no accionable, calcula firma estable, agrupa por fingerprint (`node:log:firma`) y suma `occurrences`; migración `0008_incident_occurrences.sql`.
  - Reconciliación en heartbeat: anula incidentes de log no accionables, resuelve `node_offline`, `vm_down`/`pve_probe_failed` y caídas Docker cuando la telemetría real confirma recuperación; registra eventos `incident.auto_*` en auditoría.
  - Diagnóstico determinista honesto cuando no hay patrón confirmado; se eliminó la llamada externa heredada en la ingesta de logs.
  - Automatizaciones: nota de certeza cuando el informe es determinista, prompt exige separar hechos verificados de hipótesis y agrupar repeticiones; conteo de hallazgos basado en la sección de hallazgos y sin contar negaciones como “no es crítico”.
- UI:
  - `Modal` admite tamaño (`2xl` = `max-w-6xl`) y scroll interno; el informe de automatización usa `FormattedMessage` (encabezados, listas, párrafos legibles).
  - `LogsView` abre en `Activos`, muestra `xN` en incidentes agrupados y en `Todos` atenúa los anulados.
  - El Pulso de Seguridad del dashboard solo lista incidentes activos; detalle de incidente muestra eventos agrupados.
- Verificación real en producción:
  - PVE: `qm status 100` = `running`; VM 100 y CT 101 activos; sin eventos OOM en `dmesg`/`journalctl -k`; RAM 25.2/31.4 GB con 6.2 GB disponibles y swap vacío. El incidente viejo era un falso positivo obsoleto de sondeo.
  - Reconciliación automática: 14 incidentes de log anulados y 1 `vm_down` resuelto; **0 incidentes activos** de 15 históricos.
  - Agentes `vm100` y `pve` actualizados a `0.9.0`; heartbeat y telemetría normales.
  - Informe manual nuevo (16:52 UTC): informe IA completo de ~7 KB, `Hallazgos: 8 (críticos: 0)`, 0 incidentes activos; el run anterior en fallback indicó explícitamente “Nota de certeza” y “Todo en orden”.
  - Playwright escritorio 1366x900: modal de informe 1152x828, contenido 1058 px, 13 encabezados y 9 listas formateadas, 0 errores de consola y sin overflow horizontal; móvil 390x844: modal 366 px, sin overflow; `/logs` activo vacío, `Todos` muestra 15 filas (14 anuladas atenuadas); dashboard en `/` muestra 00 activos y salud 100%.
  - Pruebas: `shared go test ./...` (incluye `logsig`), `agent go test ./...`, `server go test ./...` (incluye filtrado/agrupación/reconciliación), `system vitest` 19 archivos/48 pruebas y build Vite OK.
- Commits desplegados en `main` y `feat/hitl-remediation`: `a202ca5`, `6f22046`, `fdd497b` y `afc8f36` (producción en `afc8f36`). APK debug actualizada tras los cambios de UI.

## Notas de entorno
- Windows, workspace `C:\Users\Lenovo\Documents\ozyshield`.
- Tailscale local ve `pve` en `100.86.96.123`; `vm100` no aparece (Tailscale logged out).
- `pve` responde SSH 22 y Web/API 8006; `8443` break-glass cerrado.
- `vm100` LAN `192.168.18.250`; usuario `sysadmin`; acceso vía LAN o salto `pve` (SSH a pve puede tardar ~165s por systemd).
- Coolify en VM100 puerto 8000; OzyShield actual en contenedor `ozyshield-server` puerto 7823.
