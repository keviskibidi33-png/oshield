import { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../contexts/AuthContext'
import { useTheme } from '../../contexts/ThemeContext'
import { useI18n } from '../../contexts/I18nContext'
import { api, getApiBase } from '../../lib/api'
import { AIIcon } from '../shared/AIIcon'

const AI_PRESETS = [
  { label: 'OpenCode Zen', url: 'https://opencode.ai/zen/v1' },
  { label: 'OpenCode Inference', url: 'https://opencode.ai/inference/openai/v1' },
  { label: 'OpenAI', url: 'https://api.openai.com/v1' },
]

export function SettingsView() {
  const { user, config, isOwner } = useAuth()
  const { theme, setTheme } = useTheme()
  const { t, lang, setLang } = useI18n()
  const navigate = useNavigate()

  const [tab, setTab] = useState('appearance')
  const [totpSetup, setTotpSetup] = useState(null)
  const [totpCode, setTotpCode] = useState('')
  const [totpMsg, setTotpMsg] = useState('')
  const [totpErr, setTotpErr] = useState('')
  const [devices, setDevices] = useState([])
  const [aiBaseUrl, setAiBaseUrl] = useState('')
  const [aiApiKey, setAiApiKey] = useState('')
  const [aiKeyMasked, setAiKeyMasked] = useState('')
  const [aiHasKey, setAiHasKey] = useState(false)
  const [aiModel, setAiModel] = useState('')
  const [aiModels, setAiModels] = useState([])
  const [aiLoading, setAiLoading] = useState(false)
  const [aiTesting, setAiTesting] = useState(false)
  const [aiSaving, setAiSaving] = useState(false)
  const [aiMsg, setAiMsg] = useState('')
  const [aiErr, setAiErr] = useState('')

  useEffect(() => {
    if (tab === 'security' && isOwner) {
      api.get('/devices').then((d) => setDevices(d || [])).catch(() => setDevices([]))
    }
    if (tab === 'ai' && isOwner) {
      setAiLoading(true)
      setAiErr('')
      api.get('/ai/settings')
        .then((res) => {
          setAiBaseUrl(res?.base_url || '')
          setAiModel(res?.model || '')
          setAiKeyMasked(res?.api_key_masked || '')
          setAiHasKey(Boolean(res?.has_api_key))
          setAiApiKey('')
          if (Array.isArray(res?.models)) setAiModels(res.models)
        })
        .catch((err) => setAiErr(err.message || t('settings.aiLoadError')))
        .finally(() => setAiLoading(false))
    }
  }, [tab, isOwner, t])

  async function handleTestAI() {
    setAiTesting(true)
    setAiMsg('')
    setAiErr('')
    try {
      const res = await api.post(
        '/ai/test',
        {
          base_url: aiBaseUrl.trim(),
          api_key: aiApiKey.trim(),
          model: aiModel.trim(),
        },
        15000
      )
      if (Array.isArray(res?.models) && res.models.length > 0) {
        setAiModels(res.models)
        if (!aiModel.trim()) setAiModel(res.models[0])
      }
      setAiMsg(t('settings.aiTestSuccess'))
    } catch (err) {
      setAiErr(err.message || t('settings.aiTestError'))
    } finally {
      setAiTesting(false)
    }
  }

  async function handleSaveAI(e) {
    e.preventDefault()
    setAiSaving(true)
    setAiMsg('')
    setAiErr('')
    try {
      const res = await api.put(
        '/ai/settings',
        {
          base_url: aiBaseUrl.trim(),
          api_key: aiApiKey.trim(),
          model: aiModel.trim(),
        },
        { timeout: 10000 }
      )
      if (res?.api_key_masked) setAiKeyMasked(res.api_key_masked)
      if (typeof res?.has_api_key === 'boolean') setAiHasKey(res.has_api_key)
      setAiApiKey('')
      setAiMsg(t('settings.aiSaveSuccess'))
      window.dispatchEvent(new CustomEvent('ozyshield:ai-settings-updated'))
    } catch (err) {
      setAiErr(err.message || t('settings.aiSaveError'))
    } finally {
      setAiSaving(false)
    }
  }

  async function startTOTP() {
    setTotpErr('')
    setTotpMsg('')
    try {
      const setup = await api.post('/auth/totp/enroll', {})
      setTotpSetup(setup)
    } catch (e) {
      setTotpErr(e.message)
    }
  }

  async function verifyTOTP(e) {
    e.preventDefault()
    setTotpErr('')
    try {
      await api.post('/auth/totp/verify', { code: totpCode.trim() })
      setTotpSetup(null)
      setTotpCode('')
      setTotpMsg(t('settings.totpActive'))
    } catch (err) {
      setTotpErr(err.message)
    }
  }

  const tabs = [
    { id: 'appearance', label: t('settings.tabAppearance'), icon: 'palette' },
    { id: 'security', label: t('settings.tabSecurity'), icon: 'security' },
    ...(isOwner ? [
      { id: 'ai', label: t('settings.tabAI'), icon: 'ai' },
      { id: 'server', label: t('settings.tabServer'), icon: 'dns' },
    ] : []),
  ]

  return (
    <div className="max-w-[1100px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 space-y-6">
      <div>
        <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('settings.title')}</h1>
        <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('settings.subtitle')}</p>
      </div>

      {/* Mobile horizontal tabs */}
      <div className="md:hidden flex overflow-x-auto gap-2 pb-1">
        {tabs.map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setTab(item.id)}
            className={`flex-shrink-0 min-h-[42px] px-3.5 py-2 rounded-xl text-xs font-semibold flex items-center gap-1.5 border ${
              tab === item.id
                ? 'bg-primary text-on-primary border-primary'
                : 'bg-surface-container-lowest text-on-surface-variant border-outline-variant'
            }`}
          >
            {item.icon === 'ai' ? <AIIcon size={16} /> : <span className="material-symbols-outlined text-[16px]">{item.icon}</span>}
            {item.label}
          </button>
        ))}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-12 gap-6">
        <aside className="hidden md:flex md:col-span-3 flex-col gap-1">
          {tabs.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`px-3.5 py-2.5 rounded-xl text-sm font-medium flex items-center gap-2.5 text-left transition-colors ${
                tab === item.id
                  ? 'bg-primary/15 text-primary'
                  : 'text-on-surface-variant hover:text-on-surface hover:bg-surface-container'
              }`}
            >
              {item.icon === 'ai' ? <AIIcon size={18} /> : <span className="material-symbols-outlined text-[18px]">{item.icon}</span>}
              {item.label}
            </button>
          ))}
        </aside>

        <div className="md:col-span-9 space-y-5">
          {tab === 'appearance' && (
            <section className="tonal-card p-5 md:p-6 rounded-2xl space-y-5">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-xl bg-primary/15 flex items-center justify-center">
                  <span className="material-symbols-outlined text-primary">palette</span>
                </div>
                <div>
                  <h2 className="text-base font-semibold text-on-surface">{t('settings.tabAppearance')}</h2>
                  <p className="text-xs text-on-surface-variant">{t('settings.appearanceDesc')}</p>
                </div>
              </div>

              <div>
                <div className="text-xs font-semibold text-on-surface-variant uppercase mb-2">{t('nav.appearance')}</div>
                <div className="grid grid-cols-3 gap-2">
                  {[
                    { id: 'dark', label: t('nav.themeDark'), icon: 'dark_mode' },
                    { id: 'light', label: t('nav.themeLight'), icon: 'light_mode' },
                    { id: 'system', label: t('nav.themeSystem'), icon: 'contrast' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setTheme(opt.id)}
                      className={`min-h-[48px] p-3 rounded-xl border text-xs font-semibold flex items-center justify-center gap-2 transition-colors ${
                        theme === opt.id
                          ? 'bg-primary text-on-primary border-primary'
                          : 'bg-surface-container-low text-on-surface border-outline-variant hover:bg-surface-container'
                      }`}
                    >
                      <span className="material-symbols-outlined text-[18px]">{opt.icon}</span>
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <div className="text-xs font-semibold text-on-surface-variant uppercase mb-2">{t('nav.language')}</div>
                <div className="grid grid-cols-2 gap-2">
                  {[
                    { id: 'es', label: 'Español (ES)' },
                    { id: 'en', label: 'English (EN)' },
                  ].map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setLang(opt.id)}
                      className={`min-h-[48px] p-3 rounded-xl border text-xs font-semibold transition-colors ${
                        lang === opt.id
                          ? 'bg-primary text-on-primary border-primary'
                          : 'bg-surface-container-low text-on-surface border-outline-variant hover:bg-surface-container'
                      }`}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>
            </section>
          )}

          {tab === 'security' && (
            <section className="tonal-card p-5 md:p-6 rounded-2xl space-y-5">
              <div className="flex items-center justify-between gap-3 flex-wrap">
                <div className="flex items-center gap-3">
                  <div className="w-10 h-10 rounded-xl bg-primary/15 flex items-center justify-center">
                    <span className="material-symbols-outlined text-primary">verified_user</span>
                  </div>
                  <div>
                    <h2 className="text-base font-semibold text-on-surface">{t('settings.totpTitle')}</h2>
                    <p className="text-xs text-on-surface-variant">
                      {user?.totp_enabled ? t('settings.totpActive') : t('settings.totpInactive')}
                    </p>
                  </div>
                </div>
                {isOwner && !user?.totp_enabled && !totpSetup && (
                  <button
                    type="button"
                    onClick={startTOTP}
                    className="min-h-[42px] px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold"
                  >
                    {t('settings.enrollTotp')}
                  </button>
                )}
              </div>

              {totpSetup && (
                <form onSubmit={verifyTOTP} className="p-4 rounded-xl bg-surface-container-low border border-outline-variant space-y-3">
                  <div className="text-xs text-on-surface-variant break-all font-mono">{totpSetup.otpauth_url}</div>
                  <div className="flex gap-2">
                    <input
                      type="text"
                      inputMode="numeric"
                      maxLength={6}
                      value={totpCode}
                      onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
                      placeholder="000000"
                      className="flex-1 px-3 py-2 rounded-lg bg-background border border-outline-variant font-mono text-sm"
                    />
                    <button type="submit" className="px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold">
                      {t('common.save')}
                    </button>
                  </div>
                </form>
              )}

              {totpErr && <p className="text-xs text-error">{totpErr}</p>}
              {totpMsg && <p className="text-xs text-success">{totpMsg}</p>}

              <div className="pt-4 border-t border-outline-variant flex items-center justify-between gap-3 flex-wrap">
                <button
                  type="button"
                  onClick={() => navigate('/devices/enroll')}
                  className="min-h-[44px] px-4 py-2 rounded-xl border border-primary/40 text-primary text-xs font-semibold flex items-center gap-2"
                >
                  <span className="material-symbols-outlined text-[18px]">qr_code_scanner</span>
                  {t('settings.enrollDeviceLink')}
                </button>
                <span className="text-xs text-on-surface-variant">{(devices || []).length} devices</span>
              </div>
            </section>
          )}

          {tab === 'ai' && isOwner && (
            <section className="tonal-card p-5 md:p-6 rounded-2xl space-y-5">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-xl bg-primary/15 flex items-center justify-center">
                  <AIIcon size={20} className="text-primary" />
                </div>
                <div>
                  <h2 className="text-base font-semibold text-on-surface">{t('settings.tabAI')}</h2>
                  <p className="text-xs text-on-surface-variant">{t('settings.aiSubtitle')}</p>
                </div>
              </div>

              {aiLoading ? (
                <div className="py-6 text-xs text-on-surface-variant">{t('common.loading')}</div>
              ) : (
                <form onSubmit={handleSaveAI} className="space-y-4">
                  <div className="space-y-2">
                    <label htmlFor="ai-base-url" className="block text-xs font-semibold text-on-surface">
                      {t('settings.aiBaseUrl')}
                    </label>
                    <input
                      id="ai-base-url"
                      type="url"
                      value={aiBaseUrl}
                      onChange={(e) => setAiBaseUrl(e.target.value)}
                      placeholder="https://api.openai.com/v1"
                      className="w-full min-h-[44px] px-3.5 rounded-xl bg-surface-container-low border border-outline-variant text-sm font-mono text-on-surface focus:outline-none focus:border-primary"
                    />
                    <div className="flex flex-wrap gap-2 pt-1">
                      {AI_PRESETS.map((preset) => (
                        <button
                          key={preset.url}
                          type="button"
                          onClick={() => setAiBaseUrl(preset.url)}
                          className={`px-3 py-1.5 rounded-lg text-[11px] font-medium border transition-colors ${
                            aiBaseUrl === preset.url
                              ? 'bg-primary/15 text-primary border-primary/40'
                              : 'bg-surface-container-low text-on-surface-variant border-outline-variant hover:text-on-surface'
                          }`}
                        >
                          {preset.label}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="space-y-2">
                    <label htmlFor="ai-api-key" className="block text-xs font-semibold text-on-surface">
                      {t('settings.aiApiKey')}
                    </label>
                    <input
                      id="ai-api-key"
                      type="password"
                      value={aiApiKey}
                      onChange={(e) => setAiApiKey(e.target.value)}
                      placeholder={aiHasKey ? (aiKeyMasked || '••••••••') : t('settings.aiApiKeyPlaceholder')}
                      className="w-full min-h-[44px] px-3.5 rounded-xl bg-surface-container-low border border-outline-variant text-sm font-mono text-on-surface focus:outline-none focus:border-primary"
                    />
                    {aiHasKey && (
                      <p className="text-[11px] text-on-surface-variant">
                        {t('settings.aiKeyConfigured')}: <span className="font-mono">{aiKeyMasked || '••••••••'}</span>
                      </p>
                    )}
                  </div>

                  <div className="space-y-2">
                    <label htmlFor="ai-model" className="block text-xs font-semibold text-on-surface">
                      {t('settings.aiModel')}
                    </label>
                    {aiModels.length > 0 ? (
                      <select
                        id="ai-model"
                        value={aiModel}
                        onChange={(e) => setAiModel(e.target.value)}
                        className="w-full min-h-[44px] px-3.5 rounded-xl bg-surface-container-low border border-outline-variant text-sm font-mono text-on-surface focus:outline-none focus:border-primary"
                      >
                        <option value="">{t('settings.aiSelectModel')}</option>
                        {aiModels.map((m) => (
                          <option key={m} value={m}>{m}</option>
                        ))}
                      </select>
                    ) : (
                      <input
                        id="ai-model"
                        type="text"
                        value={aiModel}
                        onChange={(e) => setAiModel(e.target.value)}
                        placeholder="gpt-4o-mini"
                        className="w-full min-h-[44px] px-3.5 rounded-xl bg-surface-container-low border border-outline-variant text-sm font-mono text-on-surface focus:outline-none focus:border-primary"
                      />
                    )}
                  </div>

                  {aiErr && (
                    <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">{aiErr}</p>
                  )}
                  {aiMsg && (
                    <p className="text-xs text-success bg-success/10 border border-success/30 rounded-xl px-3 py-2">{aiMsg}</p>
                  )}

                  <div className="flex flex-wrap gap-3 pt-1">
                    <button
                      type="button"
                      onClick={handleTestAI}
                      disabled={aiTesting || !aiBaseUrl.trim()}
                      className="min-h-[44px] px-4 rounded-xl border border-outline-variant bg-surface-container-low text-xs font-semibold text-on-surface hover:bg-surface-container disabled:opacity-50"
                    >
                      {aiTesting ? t('settings.aiTesting') : t('settings.aiTestConnection')}
                    </button>
                    <button
                      type="submit"
                      disabled={aiSaving}
                      className="min-h-[44px] px-5 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:opacity-90 disabled:opacity-50"
                    >
                      {aiSaving ? t('common.saving') : t('settings.aiSave')}
                    </button>
                  </div>
                </form>
              )}
            </section>
          )}

          {tab === 'server' && isOwner && (
            <section className="tonal-card p-5 md:p-6 rounded-2xl space-y-4">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-xl bg-primary/15 flex items-center justify-center">
                  <span className="material-symbols-outlined text-primary">dns</span>
                </div>
                <div>
                  <h2 className="text-base font-semibold text-on-surface">{t('settings.tabServer')}</h2>
                  <p className="text-xs text-on-surface-variant">{t('settings.managedByEnv')}</p>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div className="p-4 rounded-xl bg-surface-container-low border border-outline-variant">
                  <div className="text-xs text-on-surface-variant">{t('settings.serverEndpoint')}</div>
                  <div className="text-sm font-mono text-on-surface mt-1 break-all">{getApiBase()}</div>
                </div>
                <div className="p-4 rounded-xl bg-surface-container-low border border-outline-variant">
                  <div className="text-xs text-on-surface-variant">{t('settings.registrationPolicy')}</div>
                  <div className="text-sm font-semibold text-on-surface mt-1">
                    {config?.registration_enabled ? t('settings.enabled') : t('settings.disabled')}
                  </div>
                </div>
              </div>
            </section>
          )}
        </div>
      </div>
    </div>
  )
}
