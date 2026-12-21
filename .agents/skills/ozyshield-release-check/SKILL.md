---
name: ozyshield-release-check
description: >-
  Use this skill before finalizing cross-cutting OzyShield features (API, migrations,
  AI chat, or frontend) to validate Go tests, SQL migration numbering, catalog/allowlist
  parity, frontend build/tests, and AGENTS.md sync.
---

# OzyShield Release Check

1. **Go Modules (`shared/`, `server/`, `agent/`)**:
   - Run `go vet ./...` and `go test -count=1 ./... -cover`.
2. **Migrations (`server/migrations/`)**:
   - Verify sequential numbering (`0001_...`, `0002_...`, `0003_...`) and valid `-- +goose Up` / `-- +goose Down` blocks.
3. **Catalog & Allowlist Parity**:
   - Confirm any new `action_id` exists in `shared/catalog/catalog.go`, `agent/internal/executor/executor.go`, and `deploy/*/allowlist.yaml`.
4. **Frontend (`system/`)**:
   - Run `npx vitest run` and `npm run build`.
5. **Docs**: Confirm `AGENTS.md` files reflect any structural or convention changes.

- Verify `ZeroEmojiPolicy.test.js` passes (no Unicode emojis or `smart_toy` in `system/src/**` and `system/index.html`, and `<AIIcon />` used for AI surfaces).
