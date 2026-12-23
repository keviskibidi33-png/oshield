# Docker y Docker Compose

Fuentes oficiales:
- Docker Docs: https://docs.docker.com/
- Compose: https://docs.docker.com/compose/
- Logging json-file: https://docs.docker.com/engine/logging/drivers/json-file/
- Prune: https://docs.docker.com/config/pruning/

Versión objetivo verificada: Docker Engine + Compose v2 en Ubuntu Server.

## Diagnóstico de solo lectura

- Contenedores: `docker ps -a`.
- Salud de un contenedor: `docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' <contenedor>`.
- Logs recientes: `docker logs --tail 200 <contenedor>`.
- Uso de disco Docker: `docker system df` y `du -xhd1 /var/lib/docker`.
- Imágenes: `docker images`.
- Red y puertos: `docker port <contenedor>`.

OzyShield lee Docker mediante `docker-socket-proxy` en modo solo lectura; no monta el socket real en el agente.

## Interpretación rápida

- Contenedor `exited`: revisar logs y código de salida antes de proponer `docker.start`.
- `unhealthy` o reinicios repetidos: revisar healthcheck y logs antes de `docker.restart`.
- `/var/lib/docker` > 85%: revisar imágenes, caché de build y logs json-file; proponer `docker.image_prune` o `logs.docker_truncate` solo si está en allowlist.
- No usar `docker system prune --volumes` ni limpieza de volúmenes desde el asistente.

## Remediación permitida por OzyShield

- `docker.restart`, `docker.start`, `docker.stop` sobre contenedores de la allowlist.
- `docker.image_prune` elimina imágenes no usadas >168h y caché de build; nunca volúmenes.
- `logs.docker_truncate` solo sobre el log json-file resuelto por Docker del contenedor permitido.
- Verificación posterior: contenedor Running/healthy o mejora real del uso de disco.

## Qué NO hacer

- No ejecutar `docker rm -f`, `docker volume rm`, `docker system prune -a --volumes` ni `docker compose down -v`.
- No modificar `daemon.json` ni reiniciar el daemon Docker desde el asistente.
