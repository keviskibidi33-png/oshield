# Tailscale

Fuentes oficiales:
- Documentación Tailscale: https://tailscale.com/kb/
- ACLs: https://tailscale.com/kb/1018/acls
- MagicDNS: https://tailscale.com/kb/1081/magicdns
- Troubleshooting: https://tailscale.com/kb/1023/troubleshooting

## Diagnóstico de solo lectura

- Estado y nodo: `tailscale status`.
- IP del nodo: `tailscale ip -4`.
- Salud: `tailscale netcheck`.
- Servicio: `systemctl status tailscaled`.
- Logs: `journalctl -u tailscaled -n 100 --no-pager`.
- DNS: `tailscale dns status` o `resolvectl status`.

## Interpretación rápida

- `Logged out`: requiere autenticación manual del owner; no ejecutar `tailscale up` automáticamente sin revisar ACLs.
- Nodo sin conectividad: verificar red local, firewall y estado de `tailscaled`.
- Para la app móvil fuera de LAN, usar HTTPS por Tailscale o Cloudflare Access/Tunnel según diseño.

## Seguridad

- Aplicar ACLs de mínimo privilegio entre nodos y dispositivos móviles.
- Preferir SSH por Tailscale y deshabilitar contraseñas SSH.
- No compartir auth keys en texto plano ni en el repositorio.

## Qué NO hacer

- No deshabilitar Tailscale ni cambiar ACLs desde OzyShield.
- No exponer servicios internos directamente a internet para “probar”.
