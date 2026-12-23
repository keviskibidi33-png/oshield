import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { I18nProvider } from '../../contexts/I18nContext'
import { ApprovalsView } from './ApprovalsView'

vi.mock('../../hooks/useApi', () => ({
  usePolling: () => ({
    data: [{
      id: 'inc_41',
      node_id: 'edge-01',
      service: 'systemd',
      status: 'awaiting_approval',
      timestamp: '2025-01-01T00:00:00Z',
      proposed_action: 'systemd.restart',
      proposed_params: { unit: 'api.service' },
      manual_only: false,
      attempt_count: 0,
    }],
    loading: false,
    error: null,
    refetch: vi.fn(),
  }),
}))

describe('ApprovalsView', () => {
  it('renders a live incident proposal through the existing approval sheet', () => {
    render(
      <MemoryRouter>
        <I18nProvider><ApprovalsView /></I18nProvider>
      </MemoryRouter>
    )
    expect(screen.getByRole('heading', { name: /Aprobaciones pendientes/i })).toBeInTheDocument()
    expect(screen.getByText('inc_41')).toBeInTheDocument()
    expect(screen.getByText('systemd.restart')).toBeInTheDocument()
    expect(screen.getByText(/"unit": "api.service"/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Aprobar y Ejecutar/i })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Actualizar/i })).not.toBeInTheDocument()
    const proposal = screen.getByRole('article')
    expect(proposal.querySelector('.glass-card')).toBeNull()
    expect(proposal.querySelector('.tonal-card')).toBeNull()
  })
})
