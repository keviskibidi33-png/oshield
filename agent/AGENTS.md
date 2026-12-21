# OzyShield Agent (`agent/`)

## Convenciones
- `ozyagent` corre como usuario sin privilegios (`ozyagent`), leyendo Docker vía `docker-socket-proxy` en modo solo lectura.
- `ozy-exec` es un binario mínimo invocado vía `sudo` que lee el sobre firmado por `stdin`, re-verifica la firma ECDSA P-256 contra llaves fijadas en `/etc/ozyshield/trusted_devices.d/`, valida `/etc/ozyshield/allowlist.yaml` (`root:root 0644`) y ejecuta `exec.Command` con `argv` fijo (nunca `sh -c`).
- Todo log recolectado pasa por `filter.Sanitize` antes de salir del nodo.
- En modo `pve`, `deadman` verifica que `pve` no esté en `stopping`/`poweroff` antes de emitir alertas `vm_down`.
