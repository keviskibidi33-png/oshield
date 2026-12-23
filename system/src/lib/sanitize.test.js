import { describe, expect, it } from 'vitest'
import { sanitizeSensitiveText, sanitizeStructured } from './sanitize'

describe('sensitive output redaction', () => {
  it('redacts authorization tokens, JWTs and named secret fields', () => {
    const input = 'Authorization: Bearer abc.def; api_key: sk-private password="swordfish"'
    expect(sanitizeSensitiveText(input)).not.toContain('abc.def')
    expect(sanitizeSensitiveText(input)).not.toContain('sk-private')
    expect(sanitizeSensitiveText(input)).not.toContain('swordfish')
  })

  it('redacts sensitive values in structured action parameters', () => {
    const rendered = sanitizeStructured({
      access_token: 'do-not-show',
      privateKey: 'private-material',
      passwordHash: 'password-material',
      totpSecret: 'totp-material',
      unit: 'web.service',
    })
    expect(rendered).not.toContain('do-not-show')
    expect(rendered).not.toContain('private-material')
    expect(rendered).not.toContain('password-material')
    expect(rendered).not.toContain('totp-material')
    expect(rendered).toContain('web.service')
  })
})
