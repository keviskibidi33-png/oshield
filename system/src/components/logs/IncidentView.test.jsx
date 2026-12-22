import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { IncidentView } from './IncidentView'
import { api } from '../../lib/api'

vi.mock('../../lib/api', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    patch: vi.fn(),
  },
}))

vi.mock('../../contexts/I18nContext', () => ({
  useI18n: () => ({
    t: (k) => k,
    formatRelativeTime: () => '1m',
    formatDateTime: () => '2026-12-21',
  }),
}))

vi.mock('../../features/approvals/ApprovalSheet', () => ({
  ApprovalSheet: () => <div data-testid="approval-sheet" />,
}))

describe('IncidentView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.get.mockResolvedValue([{
      id: 'inc-1',
      node_id: 'node-1',
      service: 'postgres',
      status: 'critical',
      timestamp: '2026-12-21T00:00:00Z',
      diagnosis: 'High lock contention',
      log_line: 'deadlock detected',
      remediation: ['Check pg_stat_activity'],
      attempt_count: 1,
    }])
  })

  it('renders AI action buttons and triggers re-diagnosis with 30000ms timeout', async () => {
    api.post.mockResolvedValue({ status: 'ok' })
    const onOpenChat = vi.fn()

    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView onOpenChat={onOpenChat} />} />
        </Routes>
      </MemoryRouter>
    )

    expect(await screen.findByText('incident.reviewPlan')).toBeTruthy()
    expect(screen.getByText('incident.applyPlan')).toBeTruthy()
    expect(screen.getByText('incident.rediagnose')).toBeTruthy()
    expect(screen.getByText('incident.openGuidedChat')).toBeTruthy()

    fireEvent.click(screen.getByText('incident.rediagnose'))
    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/incidents/inc-1/rediagnose', {}, 30000)
    })
  })

  it('asks AI for a plan when applying an incident without one', async () => {
    api.post.mockResolvedValue({
      incident: {
        id: 'inc-1', node_id: 'node-1', service: 'postgres', status: 'critical',
        diagnosis: 'High lock contention', manual_only: true,
        plan: ['Paso generado por IA'],
      },
    })
    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView />} />
        </Routes>
      </MemoryRouter>
    )

    fireEvent.click(await screen.findByText('incident.applyPlan'))
    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/incidents/inc-1/rediagnose', {}, 30000)
    })
    expect(await screen.findByText('Paso generado por IA')).toBeInTheDocument()
  })

  it('opens the manual plan checklist and resolves only after all steps are checked', async () => {
    api.get.mockResolvedValue([{
      id: 'inc-1', node_id: 'node-1', service: 'postgres', status: 'critical',
      timestamp: '2026-12-21T00:00:00Z', diagnosis: 'High lock contention',
      log_line: 'deadlock detected', remediation: ['deadlock detected'],
      manual_only: true, attempt_count: 0,
      plan: ['Verificar conectividad Tailscale', 'Revisar servicio ozyagent'],
    }])
    api.put.mockResolvedValue({ id: 'inc-1', status: 'resolved' })

    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView />} />
        </Routes>
      </MemoryRouter>
    )

    expect(await screen.findByText('Verificar conectividad Tailscale')).toBeInTheDocument()
    fireEvent.click(screen.getByText('incident.applyPlan'))
    expect(await screen.findByText('incident.manualPlanModalTitle')).toBeInTheDocument()

    const confirm = screen.getByRole('button', { name: 'incident.confirmManualPlan' })
    expect(confirm).toBeDisabled()
    const checkboxes = screen.getAllByRole('checkbox')
    fireEvent.click(checkboxes[0])
    fireEvent.click(checkboxes[1])
    expect(confirm).not.toBeDisabled()
    fireEvent.click(confirm)
    await waitFor(() => {
      expect(api.put).toHaveBeenCalledWith('/incidents/inc-1', { status: 'resolved' })
    })
  })
})
