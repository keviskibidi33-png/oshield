import { describe, it, expect } from 'vitest'
import es from './es.json'
import en from './en.json'

function flattenKeys(obj, prefix = '') {
  return Object.entries(obj).flatMap(([k, v]) => {
    const next = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      return flattenKeys(v, next)
    }
    return [next]
  }).sort()
}

describe('i18n dictionaries parity', () => {
  it('es.json and en.json have identical keys', () => {
    expect(flattenKeys(es)).toEqual(flattenKeys(en))
  })
})
