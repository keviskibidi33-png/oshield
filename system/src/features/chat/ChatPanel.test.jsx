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
})
