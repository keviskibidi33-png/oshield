# Cloudflare

Fuentes oficiales:
- Cloudflare Tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/
- Zero Trust Access: https://developers.cloudflare.com/cloudflare-one/applications/
- WAF: https://developers.cloudflare.com/waf/
- Rate limiting: https://developers.cloudflare.com/waf/rate-limiting-rules/
- SSL/TLS: https://developers.cloudflare.com/ssl/

## Arquitectura OzyShield

- `cloudflared` saliente desde VM100 hacia Cloudflare.
- Origen OzyShield en `http://ozyshield-server:8080` o `http://127.0.0.1:7823` según red.
- Solo se publica el hostname de OzyShield, por ejemplo `shield.geofal.com.pe`.
- Coolify, PostgreSQL, SSH y la API de Proxmox nunca se publican por el túnel.

## Capas de protección a habilitar

- DNS proxied y TLS `Full (strict)` con `Always Use HTTPS` + HSTS.
- WAF Managed Rules + OWASP Core Ruleset.
- Rate limiting: login/refresh bajo, chat medio, agentes restringidos.
- Reglas personalizadas para bloquear rutas comunes de escaneo y métodos inesperados.
- Zero Trust Access para el panel web de administración.
- DDoS protection automática de Cloudflare.
- Logs de eventos WAF/rate limit hacia el owner.

## Verificación

- `curl -I https://shield.geofal.com.pe` debe mostrar HSTS y TLS válido.
- El origen no debe ser accesible directamente desde internet.
- Validar login, API móvil y agentes después de cada cambio.
- Los tokens del túnel/API viven como secretos en Coolify/servidor, nunca en git ni logs.

## Qué NO hacer

- No exponer el túnel al panel de Coolify ni a PostgreSQL.
- No desactivar TLS estricto ni el WAF para “solucionar” un error de integración.
