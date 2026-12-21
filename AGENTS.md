# OzyShield — Guía del Repositorio

## Arquitectura
Plataforma Human-in-the-Loop (HITL) para monitoreo, diagnóstico IA (solo lectura) y remediación acotada por lista blanca, operada únicamente dentro de Tailscale (`tailcbb84a.ts.net`).

- `shared/`: Módulo Go compartido (`catalog`, `envelope`, verificación ECDSA P-256).
- `server/`: API REST central en Go 1.22+, PostgreSQL con migraciones `goose`, autenticación JWT + TOTP, motor `Diagnoser` y notificaciones FCM.
- `agent/`: Daemon sin privilegios `ozyagent` + ejecutor acotado `ozy-exec` (sudo, sin shell, valida `allowlist.yaml`).
- `system/`: Frontend React + Vite + Tailwind CSS empaquetado como APK Android con Capacitor.
- `.agents/`: Reglas y skills del proyecto (`ui-ux-standards.md`, `hitl-ai-safety.md`, `ozyshield-ui-audit`, `ozyshield-release-check`).

## Reglas globales
- Nunca ejecutar comandos de shell arbitrarios desde el servidor o agente; toda remediación pasa por `shared/catalog` y `allowlist.yaml`.
- Tanto el motor `Diagnoser` como el chat proactivo (`/v1/chat/*`) son estrictamente de solo lectura y toda acción sugerida debe validarse contra `shared/catalog` y aprobarse vía HITL (`ApprovalSheet`).
- Nunca imprimir tokens, secretos, contraseñas o llaves privadas en logs.
- Usar `log/slog` estructurado en JSON con mensajes estables de baja cardinalidad.
- Todo cambio de esquema SQL requiere una migración versionada en `server/migrations/`.
- Toda función o método público debe tener comentario GoDoc y pruebas unitarias (objetivo >= 80% de cobertura en paquetes nuevos).
- Mensajes de commit convencionales (`feat:`, `fix:`, `chore:`, `docs:`, `test:`, `refactor:`).
- **Política Cero Emojis Unicode e `<AIIcon />`**: Prohibido usar emojis Unicode en código fuente, UI o documentación operativa; usar `<AIIcon />` en `system/` para todas las superficies de IA (validado por `ZeroEmojiPolicy.test.js`).
