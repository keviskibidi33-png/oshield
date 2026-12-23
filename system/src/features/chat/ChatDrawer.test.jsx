import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { ChatDrawer } from './ChatDrawer'
import { I18nProvider } from '../../contexts/I18nContext'
import * as AuthModule from '../../contexts/AuthContext'
import * as apiModule from '../../lib/api'

describe('ChatDrawer', () => {
  const originalWidth = window.innerWidth

  afterEach(() => {
    window.innerWidth = originalWidth
    vi.restoreAllMocks()
  })

  function renderMobileDrawer(onClose) {
    window.innerWidth = 390
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: false, user: { role: 'member' } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue([])
    return render(
      <I18nProvider>
        <ChatDrawer open onClose={onClose} />
      </I18nProvider>
    )
  }

  it('opens as a modal on mobile and closes from the backdrop', () => {
    const onClose = vi.fn()
    renderMobileDrawer(onClose)
    expect(screen.getByRole('dialog', { name: 'Asistente OzyShield IA' })).toHaveAttribute('aria-modal', 'true')
    fireEvent.click(screen.getAllByRole('button', { name: 'Cerrar' })[0])
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('supports Escape to close and gives the close control initial focus', () => {
    const onClose = vi.fn()
    renderMobileDrawer(onClose)
    const closeButton = screen.getAllByRole('button', { name: 'Cerrar' }).at(-1)
    expect(closeButton).toHaveFocus()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledOnce()
  })
})
