import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { ContingencyView } from './ContingencyView'
import { I18nProvider } from '../../contexts/I18nContext'
import * as apiModule from '../../lib/api'

describe('ContingencyView', () => {
  it('displays VM 100 status from pve break-glass and requires TOTP', async () => {
    vi.spyOn(apiModule.pveContingencyApi, 'getStatus').mockResolvedValue({
      mode: 'contingency_pve',
      vm_100_status: 'status: stopped',
      recent_alerts: [{ summary: 'VM 100 unreachable' }],
    })

    render(
      <I18nProvider>
        <ContingencyView />
      </I18nProvider>
    )
    expect(await screen.findByText('status: stopped')).toBeInTheDocument()
    expect(screen.getByText('VM 100 unreachable')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Iniciar VM 100$/i }))
    expect(await screen.findByText(/código TOTP de 6 dígitos/i)).toBeInTheDocument()
  })
})
