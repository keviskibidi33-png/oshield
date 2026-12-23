const SECRET_FIELD = /\b(api[_ -]?key|client[_ -]?secret|(?:access|refresh|auth|session|device|node|fcm|enroll(?:ment)?)[_ -]?token|authorization|cookie|password(?:[_ -]?hash)?|passphrase|private[_ -]?key(?:[_ -]?pem)?|signing[_ -]?key|totp[_ -]?(?:secret|code)|jwt)\b(\s*["']?\s*[:=]\s*)(?:"(?:\\.|[^"])*"|'(?:\\.|[^'])*'|[^,\r\n;}\]]+)/gi

export function sanitizeSensitiveText(value) {
  if (value === null || value === undefined) return ''
  return String(value)
    .replace(/-----BEGIN [^-]*(?:PRIVATE KEY|SECRET)[^-]*-----[\s\S]*?-----END [^-]*(?:PRIVATE KEY|SECRET)[^-]*-----/gi, '[REDACTED PRIVATE MATERIAL]')
    .replace(SECRET_FIELD, '$1$2[REDACTED]')
    .replace(/\bBearer\s+[A-Za-z0-9._~+/-]+=*/gi, 'Bearer [REDACTED]')
    .replace(/\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b/g, '[REDACTED TOKEN]')
}

export function sanitizeStructured(value) {
  if (value === null || value === undefined) return value
  return sanitizeSensitiveText(JSON.stringify(value, null, 2))
}
