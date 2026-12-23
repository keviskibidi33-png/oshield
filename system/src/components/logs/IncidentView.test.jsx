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
      context_logs: 'Collected diagnostic context',
      remediation: ['Check pg_stat_activity'],
      plan: ['Review active database locks'],
      proposed_action: 'systemd.restart',
      proposed_params: { unit: 'api.service' },
      attempt_count: 1,
    }])
  })

  it('shows a single plan action, keeps proposal review clear, and re-diagnoses with the existing timeout', async () => {
    api.post.mockResolvedValue({ status: 'ok' })
    const onOpenChat = vi.fn()

    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView onOpenChat={onOpenChat} />} />
        </Routes>
      </MemoryRouter>
    )

    expect(await screen.findByText('incident.reviewApproval')).toBeTruthy()
    expect(screen.getByText('incident.rediagnose')).toBeTruthy()
    expect(screen.getByText('incident.openGuidedChat')).toBeTruthy()
    expect(screen.queryByText('incident.reviewPlan')).not.toBeInTheDocument()
    expect(screen.queryByText('incident.applyPlan')).not.toBeInTheDocument()
    expect(screen.queryByText('incident.hidePlanDetails')).not.toBeInTheDocument()
    fireEvent.click(screen.getByText('incident.reviewApproval'))
    expect(document.activeElement).toBe(screen.getByLabelText('approval.proposedAction'))

    fireEvent.click(screen.getByText('incident.rediagnose'))
    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/incidents/inc-1/rediagnose', {}, 30000)
    })
  })

  it('keeps plan, evidence, and records in independent accessible disclosures', async () => {
    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView />} />
        </Routes>
      </MemoryRouter>
    )

    const planTitle = await screen.findByText('incident.planTitle')
    const disclosures = [
      planTitle.closest('details'),
      screen.getByText('incident.evidenceTitle').closest('details'),
      screen.getByText('incident.recordsTitle').closest('details'),
    ]
    expect(disclosures.every(Boolean)).toBe(true)
    expect(disclosures.every((details) => !details.open)).toBe(true)

    for (const details of disclosures) {
      fireEvent.click(details.querySelector('summary'))
      expect(details.open).toBe(true)
    }

    expect(screen.getByText('Review active database locks')).toBeInTheDocument()
    expect(screen.getByText('Check pg_stat_activity')).toBeInTheDocument()
    expect(screen.getByText('Collected diagnostic context')).toBeInTheDocument()
  })

  it('generates an absent plan without opening a duplicate plan-details panel', async () => {
    const initialIncident = {
      id: 'inc-1', node_id: 'node-1', service: 'postgres', status: 'critical',
      timestamp: '2026-12-21T00:00:00Z', diagnosis: 'High lock contention',
      manual_only: true, plan: [],
    }
    const updatedIncident = {
        id: 'inc-1', node_id: 'node-1', service: 'postgres', status: 'critical',
        diagnosis: 'High lock contention', manual_only: true,
        plan: ['Paso generado por IA'],
    }
    let generated = false
    api.get.mockImplementation(() => Promise.resolve([generated ? updatedIncident : initialIncident]))
    api.post.mockImplementation(() => {
      generated = true
      return Promise.resolve({ incident: updatedIncident })
    })
    render(
      <MemoryRouter initialEntries={['/incidents/inc-1']}>
        <Routes>
          <Route path="/incidents/:id" element={<IncidentView />} />
        </Routes>
      </MemoryRouter>
    )

    fireEvent.click(await screen.findByText('incident.generatePlan'))
    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/incidents/inc-1/rediagnose', {}, 30000)
    })
    expect(await screen.findByText('Paso generado por IA')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByText('incident.planTitle').closest('details')).toHaveAttribute('open')
    })
    expect(screen.queryByText('incident.reviewPlan')).not.toBeInTheDocument()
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

    const planDetails = await screen.findByText('incident.planTitle').then((heading) => heading.closest('details'))
    expect(planDetails).not.toHaveAttribute('open')
    fireEvent.click(planDetails.querySelector('summary'))
    expect(planDetails).toHaveAttribute('open')
    expect(screen.getByText('Verificar conectividad Tailscale')).toBeInTheDocument()
    fireEvent.click(screen.getByText('incident.reviewManualPlan'))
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
