# OzyShield Mobile / Web (`system/`)

## Convenciones
- React 19 + Vite + Tailwind CSS + Capacitor Android (`androidScheme: https`).
- Sin tokens hardcodeados en el código fuente.
- Sin polling permanente en segundo plano en la app móvil; las alertas llegan por FCM y abren el detalle vía Tailscale.
- Si `GET /v1/health` no responde en 4s, cambiar automáticamente a **Modo Contingencia (pve)** contra `https://pve.tailcbb84a.ts.net:8443` sin bloquear la UI.
- Toda aprobación pasa por firma en hardware (Android Keystore ECDSA P-256 + `BiometricPrompt`) y TOTP en acciones de riesgo alto.
- Temas `Dark / Light / System` vía CSS variables RGB en `index.css` y `ThemeContext` (prohibido hardcodear hex oscuros).
- Internacionalización `ES / EN` obligatoria con `I18nContext` (`es.json` / `en.json` con paridad de claves) y cero datos demo/hardcodes.
- Diseño mobile-first (`390x844`, `BottomNavBar` en `< md`, targets `>= 44px`, cards con iconos semánticos).
- Chat proactivo IA (`/assistant` y `ChatDrawer`): toda acción sugerida debe pasar por `materialize` → `ApprovalSheet` (HITL).

- **Zero Unicode Emojis & `<AIIcon />`**: Never use Unicode emojis in `system/src/**` or `system/index.html` (verified by `ZeroEmojiPolicy.test.js`). Use `<AIIcon />` (`src/components/shared/AIIcon.jsx`) for all AI surfaces instead of `smart_toy`, `neurology`, or `auto_awesome`.
