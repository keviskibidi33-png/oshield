import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { ApprovalSheet } from './ApprovalSheet'
import { I18nProvider } from '../../contexts/I18nContext'

describe('ApprovalSheet', () => {
  it('renders manual-only notice when no catalog action is proposed', () => {
    render(
      <I18nProvider>
        <ApprovalSheet incident={{ id: 'inc_1', manual_only: true }} />
      </I18nProvider>
    )
    expect(screen.getByText(/Sin acción automática/i)).toBeInTheDocument()
  })

  it('requires 6-digit TOTP for high-risk actions', async () => {
    const { container } = render(
      <I18nProvider>
        <ApprovalSheet
          incident={{
            id: 'inc_2',
            node_id: 'pve',
            proposed_action: 'vm.start',
            proposed_params: { vmid: '100' },
            manual_only: false,
          }}
        />
      </I18nProvider>
    )
    expect(container.querySelector('.approval-sheet')).toBeInTheDocument()
    expect(container.querySelector('.glass-card')).toBeNull()
    expect(container.querySelector('.tonal-card')).toBeNull()
    expect(screen.getByText(/"vmid": "100"/)).toBeInTheDocument()
    expect(screen.getByText(/Riesgo Alto/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Aprobar y Ejecutar/i }))
    expect(await screen.findByText(/código TOTP de 6 dígitos/i)).toBeInTheDocument()
  })

  it('locks approval after three HITL attempts', () => {
    render(
      <I18nProvider>
        <ApprovalSheet
          incident={{
            id: 'inc_3',
            node_id: 'vm100',
            proposed_action: 'docker.restart',
            proposed_params: { container: 'supabase-auth' },
            manual_only: false,
            attempt_count: 3,
          }}
        />
      </I18nProvider>
    )
    expect(screen.getByText(/límite de 3 intentos HITL/i)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Aprobar y Ejecutar/i })).not.toBeInTheDocument()
  })

  it('does not offer approval for a cancelled incident', () => {
    render(
      <I18nProvider>
        <ApprovalSheet
          incident={{
            id: 'inc_cancelled',
            node_id: 'vm100',
            proposed_action: 'vm.reboot',
            proposed_params: { vmid: '100' },
            manual_only: false,
            status: 'cancelled',
          }}
        />
      </I18nProvider>
    )
    expect(screen.getByText(/ya está cerrado/i)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Aprobar y Ejecutar/i })).not.toBeInTheDocument()
  })
})
