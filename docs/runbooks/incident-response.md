# Respuesta a incidentes

Fuentes oficiales:
- NIST Incident Response: https://csrc.nist.gov/projects/incident-response
- Proxmox Security: https://pve.proxmox.com/wiki/Security
- Docker Security: https://docs.docker.com/engine/security/

## Flujo OzyShield

1. Detectar el incidente con telemetría real (disco, CPU, memoria, contenedores, VMs, systemd).
2. Investigar en solo lectura con logs contextuales y documentación de runbooks.
3. Diagnosticar causa raíz y armar plan con acción de catálogo, parámetros, verificación y criterios de fallo.
4. Aprobar con firma biométrica ECDSA P-256 y TOTP si el riesgo es alto.
5. Ejecutar en el nodo mediante `ozy-exec` con allowlist local.
6. Verificar el resultado real; si falla, rediagnosticar hasta 3 intentos y luego pasar a manual.
7. Registrar auditoría y notificar al owner por FCM.

## Incidentes de seguridad

- Credenciales comprometidas: rotar contraseña, revocar refresh tokens y dispositivos, revisar auditoría.
- Nodo sospechoso: aislar en red, no ejecutar acciones correctivas automáticas, preservar logs.
- Dispositivo perdido: revocar dispositivo y revocar tokens desde Ajustes/API.
- Ataque externo: revisar eventos WAF/Cloudflare, firewall y logs de autenticación.
- Prompt injection en logs: la IA es solo lectura; toda acción se revalida contra catálogo/allowlist y requiere aprobación humana.

## Reglas

- Nunca ejecutar shell arbitrario desde el servidor o el asistente.
- Mantener allowlists específicas; evitar comodines amplios en producción.
- Respaldar antes de cambios de infraestructura y probar restauración.
- Documentar cada cambio y mantener fecha de verificación de runbooks.
