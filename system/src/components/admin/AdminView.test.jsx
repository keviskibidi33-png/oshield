import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AdminView } from './AdminView'
import { I18nProvider } from '../../contexts/I18nContext'
import * as AuthModule from '../../contexts/AuthContext'
import * as apiModule from '../../lib/api'

describe('AdminView', () => {
  afterEach(() => vi.restoreAllMocks())

  it('shows only safe audit metadata and excludes event details', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, config: { registration_enabled: false } })
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => Promise.resolve(
      path === '/audit'
        ? [{ seq: 72, ts: '2025-02-02T11:00:00Z', actor_type: 'user', actor_id: 'u_9', event: 'user.login', target_type: 'session', target_id: 's_8', details: { password: 'must-not-render' } }]
        : []
    ))
    render(<I18nProvider><AdminView /></I18nProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Auditoría' }))
    expect(await screen.findByText('user.login')).toBeInTheDocument()
    expect(screen.getByText('user / u_9')).toBeInTheDocument()
    expect(screen.queryByText('must-not-render')).not.toBeInTheDocument()
  })

  it('creates only member accounts when server registration is enabled', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, config: { registration_enabled: true } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue([])
    const post = vi.spyOn(apiModule.api, 'post').mockResolvedValue({ id: 'u_new' })
    render(<I18nProvider><AdminView /></I18nProvider>)
    fireEvent.change(screen.getByLabelText('Nombre'), { target: { value: 'Operadora' } })
    fireEvent.change(screen.getByLabelText('Correo'), { target: { value: 'operator@example.test' } })
    fireEvent.change(screen.getByLabelText(/Contraseña inicial/i), { target: { value: 'a-long-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Crear miembro' }))
    await waitFor(() => expect(post).toHaveBeenCalledWith('/users', {
      name: 'Operadora',
      email: 'operator@example.test',
      password: 'a-long-password',
      role: 'member',
    }))
    expect(await screen.findByText('Cuenta de miembro creada.')).toBeInTheDocument()
    expect(screen.getByLabelText(/Contraseña inicial/i)).toHaveValue('')
  })
})
