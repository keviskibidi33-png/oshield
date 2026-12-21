---
trigger: model_decision
description: >-
  Enforce OzyShield UI/UX standards when creating, editing, or reviewing React/Tailwind
  components in system/src/: Dark/Light/System CSS-token theming, ES/EN i18n with zero
  hardcoded strings or demo data, mobile-first one-handed layouts (Capacitor Android),
  and mandatory icons/visual hierarchy on KPI and status cards.
---

# OzyShield UI/UX Standards

1. **Theming (`Dark / Light / System`)**:
   - Use semantic Tailwind tokens backed by RGB CSS variables (`bg-background`, `bg-surface-container-lowest`, `text-on-surface`, `border-outline-variant`, `text-primary`, etc.) defined in `system/src/index.css`.
   - Never hardcode dark hex colors (`#141617`, `#1e2022`, `#1a1c1e`) in JSX or CSS classes.
   - Theme state lives in `ThemeContext` (`localStorage['ozyshield.theme']`) and syncs `.dark` + `meta[name="theme-color"]`.

2. **i18n (`ES / EN`) & Zero Hardcodes**:
   - All user-visible text must use `t('...')` from `I18nContext` backed by `es.json` and `en.json` with identical keys (verified by `i18n.test.js`).
   - Never leave demo switches (`SWITCH USER (DEMO)`), synthetic latency/saturation metrics, fake IPs, or hardcoded `localhost:8080` / `YOUR_SERVER` strings.

3. **Mobile-First (`390x844`, Capacitor Android)**:
   - Keep `viewport-fit=cover` and `env(safe-area-inset-bottom)` padding on bottom bars.
   - Use `BottomNavBar` on `< md`, `min-h-[44px]` touch targets, and replace multi-column tables with touch cards on `< md`.
   - Never hide primary actions behind `opacity-0 group-hover:opacity-100`.

4. **Cards & Visual Hierarchy**:
   - Every KPI, node summary, incident, or approval card must include a semantic Material Symbol icon badge and accessible status contrast in both themes.
   - **Zero Unicode Emojis & `<AIIcon />`**: Never use Unicode emojis anywhere in `system/src/**` or `system/index.html` (enforced by `ZeroEmojiPolicy.test.js`). Use `<AIIcon />` (`system/src/components/shared/AIIcon.jsx`) for all AI surfaces instead of `smart_toy`, `neurology`, or `auto_awesome`.
