# Automatizaciones OzyShield

Las automatizaciones son auditorías programadas de solo lectura ejecutadas por el asistente SRE de OzyShield.

## Crear una automatización

En la sección **Automatizaciones** (solo owner):

- Nombre e instrucción en lenguaje natural.
- Frecuencia:
  - diaria a una hora concreta;
  - semanal un día y hora;
  - cada hora;
  - cron personalizado de 5 campos.
- Zona horaria, por ejemplo `America/Lima`.
- Scope: todos los nodos o un nodo concreto.
- Avisos:
  - notificación push FCM;
  - correo electrónico si SMTP está configurado.

Ejemplo de auditoría diaria a las 12:30:

- Frecuencia: Diaria
- Hora: 12:30
- Zona horaria: `America/Lima`
- Instrucción: revisar nodos, Docker/Compose, Proxmox, almacenamiento, auditoría reciente y riesgos; generar informe con recomendaciones.

## Garantías de seguridad

- Solo el owner puede crear, editar, activar, ejecutar o eliminar automatizaciones.
- Las ejecuciones usan el snapshot real en modo solo lectura.
- La automatización no puede ejecutar acciones ni aprobaciones HITL.
- Cualquier corrección sugerida queda como propuesta para aprobación humana.
- Cada ejecución y entrega queda auditada.
- Los informes se guardan en PostgreSQL con historial por automatización.

## Scheduler

- El servidor evalúa automatizaciones cada 30 segundos.
- Usa reclamación atómica en PostgreSQL (`next_run_at`) para evitar ejecuciones duplicadas.
- Reintentos manuales disponibles desde la UI con “Ejecutar ahora”.
- Si una ejecución falla, el error queda registrado en el historial.

## Correo SMTP

Variables de entorno opcionales en el servidor:

- `OZY_SMTP_HOST`
- `OZY_SMTP_PORT` (por defecto 587)
- `OZY_SMTP_USER`
- `OZY_SMTP_PASS`
- `OZY_SMTP_FROM`

Si SMTP no está configurado, el informe queda guardado y disponible en la UI; las notificaciones push FCM siguen funcionando cuando hay tokens registrados.

## Dependencias y vulnerabilidades

La integración de inventario de paquetes/imágenes con OSV.dev o Trivy forma parte de la siguiente fase. Hasta entonces, una automatización puede analizar la telemetría real disponible (OS, Docker/Compose, Proxmox, discos, auditoría) y generar recomendaciones sin inventar resultados de vulnerabilidades.
