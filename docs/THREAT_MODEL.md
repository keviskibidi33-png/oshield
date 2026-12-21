# OzyShield Threat Model

## Garantías de seguridad implementadas
1. **Superficie de red cero en Internet:** servidor, agentes y break-glass operan únicamente dentro del tailnet (`tailcbb84a.ts.net`).
2. **Servidor comprometido no puede ejecutar acciones:** cada acción requiere un sobre `ApprovalEnvelope` firmado por la llave privada ECDSA P-256 almacenada en hardware (Android Keystore + `BiometricPrompt`), verificado localmente por `ozyagent` y re-verificado por `ozy-exec` contra llaves fijadas en `/etc/ozyshield/trusted_devices.d/`.
3. **Sin shell ni comandos arbitrarios:** `ozy-exec` construye arreglos `argv` fijos desde `shared/catalog` y valida parámetros contra `/etc/ozyshield/allowlist.yaml` (`root:root 0644`, no modificable desde el servidor).
4. **Anti-replay y expiración:** cada sobre incluye un `nonce` de 128 bits y `expires_at` de 15 minutos, validados en servidor y en disco del nodo (`nonces.json`).
5. **Prompt injection:** los logs sanitizados se envían a la IA delimitados en `<TELEMETRY_DATA>` y la salida pasa por `ValidateAndClampAction`; cualquier `action_id` o parámetro fuera del catálogo se descarta (`manual_only: true`).
6. **Riesgo alto:** `systemd.restart`, `vm.start` y `vm.reboot` exigen código TOTP RFC 6238 además de firma biométrica.
