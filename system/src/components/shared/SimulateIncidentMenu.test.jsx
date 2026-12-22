import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { SimulateIncidentMenu } from './SimulateIncidentMenu'
import { api } from '../../lib/api'

vi.mock('../../lib/api', () => ({
  api: {
    post: vi.fn(),
  },
}))

vi.mock('../../contexts/AuthContext', () => ({
  useAuth: () => ({ isOwner: true }),
}))

vi.mock('../../contexts/I18nContext', () => ({
  useI18n: () => ({ t: (k) => k }),
}))

vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal()
  return { ...actual, useNavigate: () => vi.fn() }
})

describe('SimulateIncidentMenu', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.post.mockResolvedValue({ id: 'inc_sim_1' })
  })

  it('posts scenarios to /simulate-crash with a numeric timeout', async () => {
    render(<SimulateIncidentMenu />)
    fireEvent.click(screen.getByRole('button', { name: /simulate\.button/i }))
    fireEvent.click(screen.getByRole('button', { name: /simulate\.scenarios\.disk_critical/i }))

    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith('/simulate-crash', { scenario: 'disk_critical' }, 30000)
    })
  })
})
