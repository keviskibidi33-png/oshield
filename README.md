# OzyShield — Monitoreo y Remediación Human-in-the-Loop

Plataforma **Detectar → Diagnosticar (IA en solo lectura) → Aprobar en Android (Biometría + TOTP) → Ejecutar lista blanca (`ozy-exec`) → Re-verificar salud**, operada exclusivamente dentro de Tailscale (`tailcbb84a.ts.net`).

## Estructura
- [`shared/`](shared/): Catálogo de acciones acotadas y verificación criptográfica ECDSA P-256 de sobres de aprobación.
- [`server/`](server/): API REST Go, autenticación bcrypt + JWT corto + TOTP, PostgreSQL con migraciones `goose` y `audit_log` append-only, `Diagnoser` configurable (`AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL` con auto-fetch de modelos), notificaciones FCM HTTP v1.
- [`agent/`](agent/): Daemon sin privilegios `ozyagent` (watchers Docker/disco/pve, dead-man switch, break-glass en `pve`) y ejecutor `ozy-exec` (`sudo`, sin shell, valida `allowlist.yaml`).
- [`system/`](system/): Frontend React + Vite + Tailwind empaquetado como APK Android con Capacitor, FCM, QR y plugin nativo `OzyDeviceKey` (Android Keystore + `BiometricPrompt`).
- [`deploy/`](deploy/) y [`docs/`](docs/): Allowlists, `docker-socket-proxy`, [`RUNBOOK.md`](docs/RUNBOOK.md) y [`THREAT_MODEL.md`](docs/THREAT_MODEL.md).
