import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { EnrollDeviceView } from './EnrollDeviceView'
import { api } from '../../lib/api'

vi.mock('../../lib/api', () => ({
  api: {
    post: vi.fn(),
  },
}))

vi.mock('../../lib/deviceKey', () => ({
  ensureDeviceKeyPair: vi.fn(),
  setRegisteredDeviceId: vi.fn(),
}))

vi.mock('@capacitor/core', () => ({
  Capacitor: { isNativePlatform: () => false },
}))

vi.mock('@capacitor-mlkit/barcode-scanning', () => ({
  BarcodeScanner: { scan: vi.fn() },
}))

vi.mock('../../contexts/AuthContext', () => ({
  useAuth: () => ({ isOwner: true, user: { totp_enabled: true } }),
}))

vi.mock('../../contexts/I18nContext', () => ({
  useI18n: () => ({
    t: (k, vars) => (vars?.time ? `${k}:${vars.time}` : k),
    formatDateTime: (v) => String(v),
  }),
}))

vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal()
  return { ...actual, useNavigate: () => vi.fn() }
})

describe('EnrollDeviceView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.post.mockResolvedValue({
      enroll_token: 'tok_test_123',
      expires_at: '2026-12-21T23:59:00Z',
    })
  })

  it('generates an enrollment token and renders its QR', async () => {
    render(<EnrollDeviceView />)
    fireEvent.click(screen.getByRole('button', { name: /enroll\.generateToken/i }))

    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/devices/enroll/start', {})
    })
    expect(await screen.findByText('tok_test_123')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: /enroll\.qrLabel/i })).toBeInTheDocument()
  })

  it('explains that QR scanning is native-only on the web', async () => {
    render(<EnrollDeviceView />)
    fireEvent.click(screen.getByRole('button', { name: /enroll\.scanQr/i }))
    expect(await screen.findByText(/enroll\.webScannerUnavailable/i)).toBeInTheDocument()
  })
})
