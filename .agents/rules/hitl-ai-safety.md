---
trigger: always_on
description: >-
  Non-negotiable Human-in-the-Loop (HITL) and AI safety invariants across OzyShield
  (server, agent, shared, and frontend chat/approvals).
---

# OzyShield HITL & AI Safety Invariants

1. **Read-Only AI**: Both `Diagnoser` and proactive `Assistant` (`/v1/chat/*`) operate strictly in read-only mode. Every proposed `action_id` and `params` must pass `shared/catalog.Validate` against the node's `allowlist.yaml`; invalid proposals are clamped to manual-only tips.
2. **Prompt-Injection Defense**: Telemetry and live cluster snapshots injected into LLMs must be sanitized and delimited inside `<TELEMETRY_DATA>` or `<INFRASTRUCTURE_SNAPSHOT>` and treated as untrusted data.
3. **No HITL Bypass**: Executable actions suggested by incidents or AI chat must materialize into an `Incident` and go through `ApprovalSheet` (ECDSA P-256 hardware signature + TOTP for high-risk actions) before `ozy-exec` runs.
4. **Secrets & Audit**: Never log tokens, passwords, or private keys. `audit_log` is strictly append-only.
