import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'

const { apiGet, apiPost, setSessionTokens, clearSessionTokens } = vi.hoisted(() => ({
  apiGet: vi.fn(),
  apiPost: vi.fn(),
  setSessionTokens: vi.fn(),
  clearSessionTokens: vi.fn(),
}))

vi.mock('../lib/api', () => ({
  api: { get: apiGet, post: apiPost },
  clearSessionTokens,
  setSessionTokens,
}))

import { AuthProvider, useAuth } from './AuthContext'

function AuthControls() {
  const { user, login, logout, isOwner } = useAuth()
  const [error, setError] = useState('')

  return (
    <div>
      <div>{user?.email || 'signed-out'}</div>
      <div>{isOwner ? 'owner' : 'not-owner'}</div>
      {error && <div role="alert">{error}</div>}
      <button type="button" onClick={() => login('ozy@gmail.com', 'secret').catch((e) => setError(e.message))}>
        Log in
      </button>
      <button type="button" onClick={logout}>Log out</button>
    </div>
  )
}

describe('authentication', () => {
  beforeEach(() => {
    apiGet.mockReset()
    apiPost.mockReset()
    setSessionTokens.mockReset()
    clearSessionTokens.mockReset()
    localStorage.clear()
    apiGet.mockImplementation((path) => {
      if (path === '/config') return Promise.resolve({ registration_enabled: false })
      if (path === '/users/me') return Promise.resolve({ id: 'u1', email: 'ozy@gmail.com', role: 'owner' })
      return Promise.resolve({})
    })
  })

  afterEach(() => {
    vi.clearAllMocks()
  })

  it('logs in against the backend and stores tokens', async () => {
    apiPost.mockResolvedValue({
      access_token: 'access',
      refresh_token: 'refresh',
      user: { id: 'u1', email: 'ozy@gmail.com', role: 'owner' },
    })
    render(<AuthProvider><AuthControls /></AuthProvider>)
    fireEvent.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByText('ozy@gmail.com')).toBeInTheDocument()
    expect(screen.getByText('owner')).toBeInTheDocument()
    expect(apiPost).toHaveBeenCalledWith('/auth/login', { email: 'ozy@gmail.com', password: 'secret' })
    expect(setSessionTokens).toHaveBeenCalledWith('access', 'refresh')
  })

  it('logs out and clears the local session', async () => {
    localStorage.setItem('ozyshield_refresh_token', 'refresh')
    apiGet.mockImplementation((path) => {
      if (path === '/config') return Promise.resolve({})
      if (path === '/users/me') return Promise.resolve({ id: 'u1', email: 'ozy@gmail.com', role: 'owner' })
      return Promise.resolve({})
    })
    localStorage.setItem('ozyshield_access_token', 'access')
    render(<AuthProvider><AuthControls /></AuthProvider>)
    expect(await screen.findByText('ozy@gmail.com')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Log out' }))
    expect(await screen.findByText('signed-out')).toBeInTheDocument()
    expect(clearSessionTokens).toHaveBeenCalled()
  })
})
