# Coolify

Fuentes oficiales:
- Documentación Coolify: https://coolify.io/docs/
- Instalación: https://coolify.io/docs/installation
- Troubleshooting: https://coolify.io/docs/troubleshooting

Versión objetivo verificada: Coolify en VM100, puerto 8000, gestionando la app OzyShield id 65.

## Diagnóstico de solo lectura

- Contenedores Coolify: `docker ps --filter name=coolify`.
- Logs de despliegue: revisar desde el panel Coolify o `docker logs --tail 200 <contenedor>`.
- Estado de la app OzyShield: `curl -fsS http://127.0.0.1:7823/v1/health`.
- Disco del host: `df -h /var/lib/docker`; los deployments consumen imágenes y capas.
- Red: el panel 8000 debe estar restringido a LAN/Tailscale, nunca expuesto a internet.

## Operación

- OzyShield se despliega desde la rama `feat/hitl-remediation`; `main` se mantiene sincronizada.
- Un redeploy recrea el contenedor del servidor pero conserva el volumen PostgreSQL y los secretos montados.
- Antes de desplegar, verificar backup reciente y que la migración SQL sea compatible.
- Después de desplegar, validar `/v1/health`, `/v1/nodes`, login y logs sin WARN/ERROR.

## Seguridad

- Proteger el panel Coolify con contraseña fuerte, 2FA si está disponible, firewall y acceso por Tailscale/VPN.
- No pasar el panel Coolify por Cloudflare Tunnel; solo publicar el hostname de OzyShield.
- Rotar credenciales y tokens temporales; no guardarlos en el repositorio.

## Qué NO hacer

- No eliminar el stack de Coolify ni el volumen de PostgreSQL.
- No ejecutar deployments destructivos sin backup verificado.
