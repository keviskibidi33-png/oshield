# OzyShield Mobile / Web (`system/`)

## Convenciones
- React 19 + Vite + Tailwind CSS + Capacitor Android (`androidScheme: https`).
- Sin tokens hardcodeados en el código fuente.
- Sin polling permanente en segundo plano en la app móvil; las alertas llegan por FCM y abren el detalle vía Tailscale.
- Si `GET /v1/health` no responde en 4s, cambiar automáticamente a **Modo Contingencia (pve)** contra `https://pve.tailcbb84a.ts.net:8443` sin bloquear la UI.
- Toda aprobación pasa por firma en hardware (Android Keystore ECDSA P-256 + `BiometricPrompt`) y TOTP en acciones de riesgo alto.
