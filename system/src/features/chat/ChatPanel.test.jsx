import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { ChatPanel } from './ChatPanel'
import { I18nProvider } from '../../contexts/I18nContext'
import * as AuthModule from '../../contexts/AuthContext'
import * as apiModule from '../../lib/api'

describe('ChatPanel', () => {
  it('renders quick prompts and runs proactive health brief', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'post').mockResolvedValue({
      reply: 'Todo en orden: 2/2 nodos en línea.',
      health_status: 'ok',
      preventive_tips: ['Mantener dry_run durante la primera semana'],
      proposed_actions: [],
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )

    fireEvent.click(screen.getByRole('button', { name: /¿Todo en orden\?/i }))
    expect(await screen.findByText(/Todo en orden: 2\/2 nodos en línea/i)).toBeInTheDocument()
    expect(screen.getByText(/Mantener dry_run/i)).toBeInTheDocument()
  })
})
