# Proxmox VE

Fuentes oficiales:
- Administración: https://pve.proxmox.com/wiki/Administration_Guide
- API: https://pve.proxmox.com/pve-docs/api-viewer/
- Backups: https://pve.proxmox.com/wiki/Backup_and_Restore
- Almacenamiento: https://pve.proxmox.com/wiki/Storage
- Red: https://pve.proxmox.com/wiki/Network_Configuration

Versión objetivo verificada: Proxmox VE 9.x (host `pve`, kernel PVE).

## Diagnóstico de solo lectura

- Nodos y quórum: `pvecm status` o API `/api2/json/nodes`.
- Inventario: `/api2/json/nodes/{node}/qemu` y `/api2/json/nodes/{node}/lxc`.
- Almacenamiento: `/api2/json/nodes/{node}/storage` o `pvesm status`.
- Servicios PVE: `systemctl status pvedaemon pveproxy pvestatd pve-cluster`.
- Logs: `journalctl -u pvedaemon -u pveproxy -u pvestatd -n 100 --no-pager`.
- Certificados: `/etc/pve/local/pve-ssl.pem` y `/etc/pve/pve-root-ca.pem`.

OzyShield usa un token de auditoría de solo lectura (`PVEAuditor`) para consultar la API local; nunca requiere permisos de escritura para diagnosticar.

## Interpretación rápida

- `quorate` ausente o nodo sin quórum: no iniciar ni reiniciar VMs automáticamente sin revisar el clúster.
- Almacenamiento `active=0`: revisar primero el storage físico y los logs de PVE.
- VM en `stopped`: confirmar si fue apagado planificado antes de proponer `vm.start`.
- Uso de disco > 90% en storage: revisar imágenes/backups antiguos antes de cualquier limpieza.

## Remediación permitida por OzyShield

- `vm.start` y `vm.reboot` solo para VM incluidas en `allowed_vm_ids` de la allowlist.
- Toda ejecución requiere aprobación HITL firmada y TOTP por ser riesgo alto.

## Qué NO hacer

- No ejecutar `qm destroy`, `pct destroy`, `pvesm remove` ni borrar discos desde el asistente.
- No desactivar el firewall, HA ni el quórum para “hacer que funcione”.
- No exponer la API 8006 a internet.
