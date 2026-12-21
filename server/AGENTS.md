# OzyShield Server (`server/`)

## Convenciones
- Go 1.22+ (`net/http` mux con métodos y path params).
- Autenticación obligatoria en todas las rutas excepto `GET /v1/health`:
  - Rutas de usuario: `auth.RequireUser(roles...)` con JWT de corta duración (10 min).
  - Rutas de agente: `auth.RequireAgent` con token por nodo (almacenado como hash SHA-256 en BD).
- Almacenamiento en PostgreSQL (`internal/store/postgres`) implementando `db.Store`. `MemoryStore` solo se usa en tests.
- `audit_log` es append-only: prohibido hacer `UPDATE` o `DELETE`.
- Validar inputs con `http.MaxBytesReader` y devolver errores JSON consistentes sin filtrar detalles internos.
- Endpoints de chat (`/v1/chat/*`): protegidos con `auth.RequireUser`, rate limit, snapshot delimitado en `<INFRASTRUCTURE_SNAPSHOT>` anti-prompt-injection y propuestas validadas contra `shared/catalog`.

- **Zero Unicode Emojis**: Never emit Unicode emojis in API responses, logs, or AI prompts/outputs.
