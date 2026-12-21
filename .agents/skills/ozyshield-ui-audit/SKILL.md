---
name: ozyshield-ui-audit
description: >-
  Use this skill to audit OzyShield frontend changes in system/ for visual regressions,
  broken Dark/Light/System theme switching, missing ES/EN i18n keys, hardcoded demo/mock
  data, missing card icons, or mobile layout overflow at 390x844 before completing a UI task.
---

# OzyShield UI Audit

1. **Static Scan (`system/src/`)**:
   - Check for hardcoded dark hex colors (`#141617`, `#1e2022`, `#1a1c1e`) or leftover demo strings (`DEMO`, `YOUR_SERVER`, `localhost:8080`, `admin@ozyshield.local`).
   - Verify `es.json` and `en.json` key parity.
2. **Automated Checks**:
   - Run `cd system && npx vitest run && npm run build`.
3. **Responsive & Theme Verification**:
   - Check `Dark`, `Light`, and `System` modes across `LoginView`, `Dashboard`, `Nodes`, `Logs`, `IncidentView`, `AssistantView`, and `Settings`.
   - Verify mobile viewport (`390x844`) has no horizontal overflow, bottom navigation is reachable with one hand, and all KPI/summary cards include icons.
4. **Report**: Summarize findings by `file:line` with Pass/Fail status.

- Verify **Zero Unicode Emojis** and **`<AIIcon />`** usage (no `smart_toy`, `neurology`, `auto_awesome`, or Unicode emojis in `system/src/**` or `system/index.html`).
