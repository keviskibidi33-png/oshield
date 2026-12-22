import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { SettingsView } from './SettingsView'
import { api } from '../../lib/api'

vi.mock('../../lib/api', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
  },
  getApiBase: () => 'http://localhost:8080/v1',
}))

vi.mock('../../contexts/AuthContext', () => ({
  useAuth: () => ({
    user: { username: 'admin', role: 'owner' },
    config: { registration_enabled: false },
    isOwner: true,
  }),
}))

vi.mock('../../contexts/ThemeContext', () => ({
  useTheme: () => ({ theme: 'dark', setTheme: vi.fn() }),
}))

const stableT = (k) => k
const stableSetLang = vi.fn()

vi.mock('../../contexts/I18nContext', () => ({
  useI18n: () => ({ t: stableT, lang: 'es', setLang: stableSetLang }),
}))

describe('SettingsView Motor IA tab', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.get.mockResolvedValue({
      base_url: 'https://api.openai.com/v1',
      model: 'gpt-4o-mini',
      has_api_key: true,
      api_key_masked: 'sk-****1234',
      models: ['gpt-4o-mini', 'gpt-4o'],
    })
  })

  it('loads AI settings, tests connection, and saves settings for owner', async () => {
    api.post.mockResolvedValue({ models: ['deepseek-v4-pro', 'kimi-k3'], used_model: 'deepseek-v4-pro' })
    api.put.mockResolvedValue({ has_api_key: true, api_key_masked: 'sk-****1234', active: true })

    render(
      <MemoryRouter>
        <SettingsView />
      </MemoryRouter>
    )

    const aiTabButtons = screen.getAllByText('settings.tabAI')
    fireEvent.click(aiTabButtons[0])

    await waitFor(() => {
      expect(api.get).toHaveBeenCalledWith('/ai/settings')
    })

    expect(await screen.findByText('OpenCode Go')).toBeTruthy()
    expect(screen.getByText('OpenCode Console')).toBeTruthy()
    fireEvent.click(screen.getByText('OpenCode Go'))

    fireEvent.click(screen.getByText('settings.aiTestConnection'))
    await waitFor(() => {
      expect(api.post).toHaveBeenCalledWith(
        '/ai/test',
        expect.objectContaining({ base_url: 'https://opencode.ai/inference/go/openai/v1' }),
        15000
      )
    })

    fireEvent.click(screen.getByText('settings.aiSave'))
    await waitFor(() => {
      expect(api.put).toHaveBeenCalledWith(
        '/ai/settings',
        expect.objectContaining({ provider: 'openai_compat', base_url: 'https://opencode.ai/inference/go/openai/v1', model: 'deepseek-v4-pro' }),
        { timeout: 10000 }
      )
    })
  })
})
