# Ubuntu Server

Fuentes oficiales:
- Documentación Ubuntu Server: https://documentation.ubuntu.com/server/
- systemd: https://www.freedesktop.org/software/systemd/man/latest/systemctl.html
- journalctl: https://www.freedesktop.org/software/systemd/man/latest/journalctl.html
- Netplan: https://netplan.readthedocs.io/en/stable/
- UFW: https://help.ubuntu.com/community/UFW

Versión objetivo verificada: Ubuntu Server 24.04 LTS / 22.04 LTS.

## Diagnóstico de solo lectura

- Estado del sistema: `systemctl is-system-running`.
- Unidades fallidas: `systemctl --failed --no-legend --plain`.
- Uptime y carga: `uptime`, `cat /proc/loadavg`.
- Memoria: `free -h` o `/proc/meminfo`.
- Discos: `df -h`, `lsblk -f`, `du -xhd1 /var/lib/docker`.
- Red: `ip -br addr`, `ip route`, `resolvectl status`, `ss -lntup`.
- Journal: `journalctl -p err -n 100 --no-pager`.
- Servicios: `systemctl status <unidad> --no-pager`.
- Actualizaciones: `apt list --upgradable` y `test -f /var/run/reboot-required`.

## Interpretación rápida

- `degraded`: revisar unidades fallidas antes de reiniciar el nodo.
- Disco > 85%: identificar directorios grandes en solo lectura; no borrar rutas de datos sin plan.
- Servicio `failed`: revisar `systemctl status` y `journalctl -u <unidad>` antes de proponer `systemd.restart`.
- Cambios de red: validar Netplan con `netplan try` antes de aplicar; no hacer cambios remotos sin ventana.

## Remediación permitida por OzyShield

- `systemd.restart` solo sobre unidades listadas en la allowlist del nodo.
- `logs.journal_vacuum` solo con tamaños permitidos (`200M`, `500M`, `1G`).
- Revisar el uso de disco antes y después de la limpieza.

## Qué NO hacer

- No usar `rm -rf`, `mkfs`, `dd`, `iptables -F` ni cambiar contraseñas/SSH desde el asistente.
- No ejecutar `reboot` del host desde OzyShield.
- No deshabilitar `ufw` ni `tailscaled` para probar conectividad.
