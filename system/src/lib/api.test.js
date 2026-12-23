import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@capacitor/core', () => ({
  Capacitor: { isNativePlatform: vi.fn() },
}))

import { Capacitor } from '@capacitor/core'
import { getApiBase, getApiEndpointLabel, getApiServerOrigin, getBreakglassBase } from './api'

describe('API endpoint configuration', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.stubEnv('VITE_API_BASE_URL', '')
    vi.stubEnv('VITE_PVE_BREAKGLASS_URL', '')
    Capacitor.isNativePlatform.mockReturnValue(false)
  })

  afterEach(() => {
    vi.unstubAllEnvs()
  })

  it('uses the same-origin API path in a browser', () => {
    expect(getApiBase()).toBe('/v1')
  })

  it('requires an explicit API base for native builds', () => {
    Capacitor.isNativePlatform.mockReturnValue(true)
    expect(getApiBase()).toBe('')
  })

  it('uses configured and user-selected API bases without a trailing slash', () => {
    vi.stubEnv('VITE_API_BASE_URL', 'https://api.example.test/v1/')
    expect(getApiBase()).toBe('https://api.example.test/v1')

    localStorage.setItem('ozyshield_server_url', 'https://custom.example.test/v1/')
    expect(getApiBase()).toBe('https://custom.example.test/v1')
  })

  it('does not display URL credentials, query strings or fragments', () => {
    localStorage.setItem('ozyshield_server_url', 'https://user:password@api.example.test/v1?access_token=secret#private')
    expect(getApiEndpointLabel()).toBe('https://api.example.test/v1')
    expect(getApiServerOrigin()).toBe('https://api.example.test')
  })

  it('uses the current browser origin for the same-origin API path', () => {
    expect(getApiServerOrigin()).toBe(window.location.origin)
  })

  it('does not assume a break-glass host when none is configured', () => {
    expect(getBreakglassBase()).toBe('')

    vi.stubEnv('VITE_PVE_BREAKGLASS_URL', 'https://breakglass.example.test/')
    expect(getBreakglassBase()).toBe('https://breakglass.example.test')
  })
})
