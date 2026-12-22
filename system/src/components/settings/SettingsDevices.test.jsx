import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { SettingsView } from './SettingsView'
import { I18nProvider } from '../../contexts/I18nContext'
import { api } from '../../lib/api'

vi.mock('../../lib/api', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
  },
  getApiBase: () => 'http://localhost:8080/v1',
}))

vi.mock('../../contexts/AuthContext', () => ({
  useAuth: () => ({
    user: { id: 'owner-001', name: 'Owner', role: 'owner', totp_enabled: true },
    config: { registration_enabled: false },
    isOwner: true,
    refreshUser: vi.fn(),
  }),
}))

vi.mock('../../contexts/ThemeContext', () => ({
  useTheme: () => ({ theme: 'dark', setTheme: vi.fn() }),
}))

describe('SettingsView devices', () => {
  let revoked

  beforeEach(() => {
    vi.clearAllMocks()
    revoked = false
    localStorage.clear()
    localStorage.setItem('ozyshield_device_id', 'dev_1')
    const device = () => ({
      id: 'dev_1',
      user_id: 'owner-001',
      name: 'Pixel 9',
      fingerprint: 'abc123def456',
      created_at: '2026-12-21T10:00:00Z',
      last_used_at: '2026-12-21T11:30:00Z',
      approval_count: 2,
      public_key_algorithm: 'ECDSA P-256',
      capabilities: ['biometric_signature', 'hitl_approval', 'totp_high_risk', 'catalog_only'],
      revoked_at: revoked ? '2026-12-22T01:00:00Z' : null,
    })
    api.get.mockImplementation((path) => {
      if (path === '/devices') return Promise.resolve([device()])
      if (path === '/ai/settings') return Promise.resolve({ base_url: '', model: '', has_api_key: false })
      return Promise.resolve({})
    })
    api.post.mockImplementation((path) => {
      if (path === '/devices/dev_1/revoke') {
        revoked = true
        return Promise.resolve({ id: 'dev_1', revoked_at: '2026-12-22T01:00:00Z' })
      }
      return Promise.resolve({})
    })
  })

  it('shows singular device count, capabilities and revokes the device', async () => {
    render(
      <MemoryRouter>
        <I18nProvider>
          <SettingsView />
        </I18nProvider>
      </MemoryRouter>
    )

    const securityButtons = screen.getAllByText('Seguridad y Dispositivos')
    fireEvent.click(securityButtons[0])

    expect(await screen.findByText('1 dispositivo vinculado')).toBeInTheDocument()
    expect(screen.getByText('Pixel 9')).toBeInTheDocument()
    expect(screen.getByText('abc123def456')).toBeInTheDocument()
    expect(screen.getByText('ECDSA P-256')).toBeInTheDocument()
    expect(screen.getByText('Firma biométrica de aprobaciones')).toBeInTheDocument()
    expect(screen.getByText('TOTP obligatorio en riesgo alto')).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument()

    fireEvent.click(screen.getAllByRole('button', { name: /Desvincular/i })[0])
    expect(await screen.findByText('Desvincular dispositivo')).toBeInTheDocument()
    expect(screen.getByText(/dejará de poder firmar nuevas aprobaciones/i)).toBeInTheDocument()

    const unlinkButtons = screen.getAllByRole('button', { name: /^Desvincular$/i })
    fireEvent.click(unlinkButtons[unlinkButtons.length - 1])

    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/devices/dev_1/revoke', {})
    })
    expect(await screen.findByText(/Dispositivo desvinculado: Pixel 9/i)).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getAllByText('Revocado').length).toBeGreaterThan(0)
    })
    expect(localStorage.getItem('ozyshield_device_id')).toBeNull()
  })
})
