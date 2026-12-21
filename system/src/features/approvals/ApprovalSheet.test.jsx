import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { ApprovalSheet } from './ApprovalSheet'

describe('ApprovalSheet', () => {
  it('renders manual-only notice when no catalog action is proposed', () => {
    render(<ApprovalSheet incident={{ id: 'inc_1', manual_only: true }} />)
    expect(screen.getByText(/Sin acción automática/i)).toBeInTheDocument()
  })

  it('requires 6-digit TOTP for high-risk actions', async () => {
    render(
      <ApprovalSheet
        incident={{
          id: 'inc_2',
          node_id: 'pve',
          proposed_action: 'vm.start',
          proposed_params: { vmid: '100' },
          manual_only: false,
        }}
      />
    )
    expect(screen.getByText(/Riesgo Alto/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Aprobar y Ejecutar/i }))
    expect(await screen.findByText(/código TOTP de 6 dígitos/i)).toBeInTheDocument()
  })
})
