import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, afterEach } from 'vitest'
import { ChatPanel } from './ChatPanel'
import { I18nProvider } from '../../contexts/I18nContext'
import * as AuthModule from '../../contexts/AuthContext'
import * as apiModule from '../../lib/api'

describe('ChatPanel', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('starts a new server conversation from the empty state', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: false, user: { role: 'member' } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue([])
    vi.spyOn(apiModule.api, 'post').mockResolvedValue({ id: 'chat_new' })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )

    expect(screen.getByText('Una pregunta ayuda a ver el panorama')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Nueva conversación/i }))
    await waitFor(() => {
      expect(apiModule.api.post).toHaveBeenCalledWith('/chat/sessions', { title: 'Nueva conversación' })
    })
    expect(localStorage.getItem('ozyshield_chat_session_id')).toBe('chat_new')
  })

  it('renders quick prompts and runs proactive health brief', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue({ mode: 'heuristic', models: [] })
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

  it('renders structured incident diagnosis and plan with provider metadata', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue({ mode: 'heuristic', models: [] })
    vi.spyOn(apiModule.api, 'post').mockResolvedValue({
      session_id: 'chat_1',
      message: {
        id: 'msg_a',
        role: 'assistant',
        content: 'Hola. Tengo 1 incidente activo y su plan.',
        health_status: 'critical',
        model: 'heuristic',
        provider: 'heuristic',
        incident_feedback: [{
          incident_id: 'inc_1',
          node_id: 'vm100',
          service: 'docker',
          status: 'critical',
          diagnosis: 'Uso elevado de disco.',
          evidence: ['disk usage reached 96%'],
          plan: ['Depurar imágenes Docker antiguas', 'Verificar salud tras ejecutar'],
          proposed_action: 'docker.image_prune',
          risk: 'medium',
        }],
        proposals: [],
      },
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'de qué tratan los problemas' } })
    fireEvent.click(screen.getByRole('button', { name: /^Enviar$/i }))

    expect(await screen.findByText('Diagnóstico y plan')).toBeInTheDocument()
    expect(screen.getByText('Uso elevado de disco.')).toBeInTheDocument()
    expect(screen.getByText('Depurar imágenes Docker antiguas')).toBeInTheDocument()
    expect(screen.getByText(/Modo heurístico local/i)).toBeInTheDocument()
  })

  it('shows agent activity in the sidebar and cancels a queued action', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    const recent = new Date(Date.now() - 60 * 1000).toISOString()
    const expires = new Date(Date.now() + 14 * 60 * 1000).toISOString()
    const action = {
      id: 'act_1',
      incident_id: 'inc_sim_1',
      node_id: 'vm100',
      action_id: 'docker.image_prune',
      params: {},
      risk: 'medium',
      status: 'approved',
      created_at: recent,
      expires_at: expires,
      incident_status: 'approved',
      node_mode: 'dry_run',
      cancellable: true,
    }
    let cancelled = false
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/actions') {
        return Promise.resolve({
          actions: [{
            ...action,
            status: cancelled ? 'cancelled' : 'approved',
            cancellable: !cancelled,
            completed_at: cancelled ? new Date().toISOString() : undefined,
          }],
        })
      }
      return Promise.resolve({ mode: 'heuristic', models: [] })
    })
    vi.spyOn(apiModule.api, 'post').mockImplementation(() => {
      cancelled = true
      return Promise.resolve({
        ...action,
        status: 'cancelled',
        cancellable: false,
        completed_at: new Date().toISOString(),
      })
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )

    expect((await screen.findAllByText('Actividad del agente')).length).toBeGreaterThan(0)
    expect(screen.getByText('docker.image_prune')).toBeInTheDocument()
    expect(screen.getAllByText(/Simulación \(dry_run\)/).length).toBeGreaterThan(0)
    fireEvent.click(screen.getByRole('button', { name: /Cancelar acción/i }))
    await waitFor(() => {
      expect(apiModule.api.post).toHaveBeenCalledWith('/actions/act_1/cancel', {})
    })
    expect(await screen.findByText('Cancelada')).toBeInTheDocument()
  })

  it('renders the agent activity and status timeline for an approved action', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    const recent = new Date(Date.now() - 60 * 1000).toISOString()
    const expires = new Date(Date.now() + 14 * 60 * 1000).toISOString()
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/actions') {
        return Promise.resolve({ actions: [{
          id: 'act_1', incident_id: 'inc_sim_1', node_id: 'vm100', action_id: 'docker.image_prune',
          params: {}, risk: 'medium', status: 'approved', created_at: recent,
          expires_at: expires, incident_status: 'approved', node_mode: 'dry_run', cancellable: true,
        }] })
      }
      return Promise.resolve({ mode: 'heuristic', models: [] })
    })
    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    expect((await screen.findAllByText('Actividad del agente')).length).toBeGreaterThan(0)
    expect(screen.getByText(/Esperando que el agente recoja la orden/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Cancelar acción/i })).toBeInTheDocument()
  })

  it('restores the active chat session after remount', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    localStorage.setItem('ozyshield_chat_session_id', 'chat_saved')
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/chat/sessions/chat_saved/messages') {
        return Promise.resolve([
          { id: 'm1', role: 'user', content: '¿Estado del servidor?' },
          {
            id: 'm2', role: 'assistant', content: 'El nodo pve está en línea.',
            health_status: 'ok', provider: 'openai_compat', model: 'deepseek-v4-pro',
          },
        ])
      }
      if (path === '/ai/models') return Promise.resolve({ mode: 'openai_compat', models: ['deepseek-v4-pro'] })
      if (path === '/actions') return Promise.resolve({ actions: [] })
      return Promise.resolve({})
    })
    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    expect(await screen.findByText('¿Estado del servidor?')).toBeInTheDocument()
    expect(await screen.findByText('El nodo pve está en línea.')).toBeInTheDocument()
    expect(screen.getAllByText(/deepseek-v4-pro/i).length).toBeGreaterThan(0)
  })

  it('loads saved server conversations and restores a selected history item', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/chat/sessions') return Promise.resolve([{ id: 'saved_2', title: 'Revisión de nodo' }])
      if (path === '/chat/sessions/saved_2/messages') {
        return Promise.resolve([{ id: 'history_msg', role: 'assistant', content: 'Conversación recuperada del servidor.' }])
      }
      if (path === '/ai/models') return Promise.resolve({ mode: 'heuristic', models: [] })
      if (path === '/actions') return Promise.resolve({ actions: [] })
      return Promise.resolve({})
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.click(await screen.findByText(/Historial de conversaciones/))
    fireEvent.click(await screen.findByRole('button', { name: 'Revisión de nodo' }))
    expect(await screen.findByText('Conversación recuperada del servidor.')).toBeInTheDocument()
    expect(localStorage.getItem('ozyshield_chat_session_id')).toBe('saved_2')
  })

  it('deletes a saved server conversation after confirmation', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/chat/sessions') return Promise.resolve([{ id: 'saved_delete', title: 'Registro antiguo' }])
      if (path === '/ai/models') return Promise.resolve({ mode: 'heuristic', models: [] })
      if (path === '/actions') return Promise.resolve({ actions: [] })
      return Promise.resolve({})
    })
    const del = vi.spyOn(apiModule.api, 'del').mockResolvedValue({})
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.click(await screen.findByText(/Historial de conversaciones/))
    fireEvent.click(await screen.findByRole('button', { name: /Eliminar conversación: Registro antiguo/i }))
    await waitFor(() => expect(del).toHaveBeenCalledWith('/chat/sessions/saved_delete'))
    expect(screen.queryByRole('button', { name: 'Registro antiguo' })).not.toBeInTheDocument()
  })

  it('disables a stale proposal whose incident is already closed', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockResolvedValue({ mode: 'heuristic', models: [] })
    vi.spyOn(apiModule.api, 'post')
      .mockResolvedValueOnce({
        session_id: 'chat_1',
        message: {
          id: 'msg_a',
          role: 'assistant',
          content: 'Hay una acción sugerida.',
          health_status: 'critical',
          provider: 'heuristic',
          model: 'heuristic',
          proposals: [{
            id: 'prop_closed', node_id: 'vm100', action_id: 'docker.start',
            params: { container: 'supabase-auth' }, risk: 'medium', rationale: 'Iniciar contenedor',
          }],
        },
      })
      .mockRejectedValueOnce(Object.assign(new Error('closed'), { code: 'incident_closed' }))

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'hola' } })
    fireEvent.click(screen.getByRole('button', { name: /^Enviar$/i }))

    const solve = await screen.findByRole('button', { name: /Solucionar \/ Corregir/i })
    fireEvent.click(solve)
    await waitFor(() => {
      expect(screen.getAllByText(/Este incidente está cerrado/i).length).toBeGreaterThan(0)
    })
    expect(screen.queryByRole('button', { name: /Solucionar \/ Corregir/i })).not.toBeInTheDocument()
  })

  it('does not turn assistant fields into an approval when the server incident has no proposal', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/incidents') {
        return Promise.resolve([{ id: 'inc_1', status: 'active', manual_only: true }])
      }
      return Promise.resolve([])
    })
    vi.spyOn(apiModule.api, 'post').mockResolvedValue({
      session_id: 'chat_1',
      message: {
        id: 'msg_a',
        role: 'assistant',
        content: 'Hay una sugerencia.',
        proposals: [{
          incident_id: 'inc_1',
          action_id: 'systemd.restart',
          params: { unit: 'ssh.service' },
        }],
      },
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'revisa el incidente' } })
    fireEvent.click(screen.getByRole('button', { name: /^Enviar$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Solucionar \/ Corregir/i }))

    expect(await screen.findByText(/no está asociada a un incidente activo/i)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Aprobar y Ejecutar/i })).not.toBeInTheDocument()
  })

  it('keeps proposal materialization behind ApprovalSheet and lets Escape dismiss that sheet', async () => {
    vi.spyOn(AuthModule, 'useAuth').mockReturnValue({ isOwner: true, user: { role: 'owner' } })
    vi.spyOn(apiModule.api, 'get').mockImplementation((path) => {
      if (path === '/chat/sessions') return Promise.resolve([])
      if (path === '/ai/models') return Promise.resolve({ mode: 'heuristic', models: [] })
      if (path === '/actions') return Promise.resolve({ actions: [] })
      return Promise.resolve([])
    })
    vi.spyOn(apiModule.api, 'post').mockImplementation((path) => {
      if (path === '/chat/messages') {
        return Promise.resolve({
          session_id: 'chat_1',
          message: {
            id: 'msg_a',
            role: 'assistant',
            content: 'Hay una propuesta para revisar.',
            proposals: [{ id: 'prop_1', action_id: 'docker.restart', node_id: 'vm100', params: {}, risk: 'medium' }],
          },
        })
      }
      if (path === '/chat/proposals/prop_1/materialize') {
        return Promise.resolve({
          id: 'inc_1',
          node_id: 'vm100',
          status: 'active',
          proposed_action: 'docker.restart',
          proposed_params: {},
          manual_only: false,
        })
      }
      return Promise.resolve({})
    })

    render(
      <I18nProvider>
        <ChatPanel />
      </I18nProvider>
    )
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'revisa esta propuesta' } })
    fireEvent.click(screen.getByRole('button', { name: /^Enviar$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Solucionar \/ Corregir/i }))
    expect(await screen.findByRole('button', { name: /Aprobar y Ejecutar/i })).toBeInTheDocument()
    expect(apiModule.api.post).toHaveBeenCalledWith('/chat/proposals/prop_1/materialize', {})
    fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: /Aprobar y Ejecutar/i })).not.toBeInTheDocument()
    })
  })
})
