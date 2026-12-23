# PostgreSQL

Fuentes oficiales:
- Documentación PostgreSQL 15: https://www.postgresql.org/docs/15/index.html
- Backup y restore: https://www.postgresql.org/docs/15/backup.html
- Administración: https://www.postgresql.org/docs/15/admin.html

Versión objetivo verificada: PostgreSQL 15 (contenedor `ozyshield-db` en producción).

## Diagnóstico de solo lectura

- Estado del contenedor: `docker inspect --format '{{.State.Status}}' ozyshield-db`.
- Salud: `pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"`.
- Conexiones: `SELECT count(*) FROM pg_stat_activity;`.
- Tamaño de base: `SELECT pg_size_pretty(pg_database_size(current_database()));`.
- Locks/bloqueos: revisar `pg_stat_activity` y logs del contenedor.
- Logs: `docker logs --tail 200 ozyshield-db`.
- Backups: verificar volumen `pgdata` y copias externas cifradas.

## Interpretación rápida

- `pg_isready` falla: revisar disco, memoria y logs antes de reiniciar.
- Disco lleno en el host: PostgreSQL puede dejar de escribir; priorizar liberar espacio de forma segura.
- Nunca exponer el puerto 5432 fuera de la red interna de Docker.

## Operación y seguridad

- La base de producción usa volumen persistente; no recrear el volumen para “limpiar”.
- Backups fuera del host y prueba de restauración periódica.
- Credenciales solo por variables de entorno/gestor de secretos, nunca en git ni logs.
- `audit_log` es append-only por trigger; no deshabilitar triggers de integridad.

## Qué NO hacer

- No ejecutar `DROP DATABASE`, `TRUNCATE`, `DELETE` masivos ni deshabilitar el trigger de auditoría desde el asistente.
- No publicar PostgreSQL en internet ni en la LAN sin firewall.
