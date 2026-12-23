import { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../contexts/AuthContext'
import { useTheme } from '../../contexts/ThemeContext'
import { useI18n } from '../../contexts/I18nContext'
import { api, getApiEndpointLabel } from '../../lib/api'
import { copyToClipboard } from '../../lib/clipboard'
import { clearRegisteredDevice, getRegisteredDeviceId } from '../../lib/deviceKey'
import { AIIcon } from '../shared/AIIcon'
import { Modal } from '../shared/Modal'
import { QRCode } from '../shared/QRCode'

const CAPABILITY_META = {
  biometric_signature: { labelKey: 'settings.capBiometric', icon: 'fingerprint' },
  hitl_approval: { labelKey: 'settings.capHitl', icon: 'verified_user' },
  totp_high_risk: { labelKey: 'settings.capTotp', icon: 'password' },
  catalog_only: { labelKey: 'settings.capCatalogOnly', icon: 'fact_check' },
}

const AI_PRESETS = [
  { label: 'OpenCode Go', url: 'https://opencode.ai/inference/go/openai/v1' },
  { label: 'OpenCode Console', url: 'https://opencode.ai/inference/openai/v1' },
  { label: 'OpenAI', url: 'https://api.openai.com/v1' },
]

export function SettingsView() {
  const { user, config, isOwner, refreshUser } = useAuth()
  const { theme, setTheme } = useTheme()
  const { t, lang, setLang, formatDateTime } = useI18n()
  const navigate = useNavigate()

  const [tab, setTab] = useState('appearance')
  const [totpSetup, setTotpSetup] = useState(null)
  const [totpCode, setTotpCode] = useState('')
  const [totpMsg, setTotpMsg] = useState('')
  const [totpErr, setTotpErr] = useState('')
  const [devices, setDevices] = useState([])
  const [devicesLoading, setDevicesLoading] = useState(false)
  const [deviceError, setDeviceError] = useState('')
  const [deviceMsg, setDeviceMsg] = useState('')
  const [revokeTarget, setRevokeTarget] = useState(null)
  const [revoking, setRevoking] = useState(false)
  const [aiBaseUrl, setAiBaseUrl] = useState('')
  const [aiApiKey, setAiApiKey] = useState('')
  const [aiKeyMasked, setAiKeyMasked] = useState('')
  const [aiHasKey, setAiHasKey] = useState(false)
  const [aiActive, setAiActive] = useState(null)
  const [aiProvider, setAiProvider] = useState('')
  const [aiModel, setAiModel] = useState('')
  const [aiModels, setAiModels] = useState([])
  const [aiLoading, setAiLoading] = useState(false)
  const [aiTesting, setAiTesting] = useState(false)
  const [aiSaving, setAiSaving] = useState(false)
  const [aiMsg, setAiMsg] = useState('')
  const [aiErr, setAiErr] = useState('')

  useEffect(() => {
    if (tab === 'security' && isOwner) {
      loadDevices()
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
          setAiActive(typeof res?.active === 'boolean' ? res.active : null)
          setAiProvider(res?.provider || '')
          setAiApiKey('')
          if (Array.isArray(res?.models)) setAiModels(res.models)
        })
        .catch((err) => setAiErr(err.message || t('settings.aiLoadError')))
        .finally(() => setAiLoading(false))
    }
  }, [tab, isOwner, t])

  async function loadDevices() {
    setDevicesLoading(true)
    setDeviceError('')
    try {
      const list = await api.get('/devices')
      setDevices(Array.isArray(list) ? list : [])
    } catch (err) {
      setDevices([])
      setDeviceError(err.message || t('settings.loadDevicesError'))
    } finally {
      setDevicesLoading(false)
    }
  }

  async function handleRevokeDevice() {
    if (!revokeTarget || revoking) return
    const target = revokeTarget
    setRevoking(true)
    setDeviceError('')
    setDeviceMsg('')
    try {
      await api.post(`/devices/${target.id}/revoke`, {})
      if (getRegisteredDeviceId() === target.id) clearRegisteredDevice()
      setRevokeTarget(null)
      setDeviceMsg(t('settings.deviceUnlinked', { name: target.name || target.id }))
      await loadDevices()
    } catch (err) {
      setRevokeTarget(null)
      setDeviceError(err.message || t('settings.revokeDeviceError'))
    } finally {
      setRevoking(false)
    }
  }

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
        const current = aiModel.trim()
        const preferred = res.used_model || res.models[0]
        if (!current || !res.models.includes(current)) setAiModel(preferred)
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
    setAiMsg('')
    setAiErr('')
    if (/opencode\.ai/i.test(aiBaseUrl) && /-free$/i.test(aiModel.trim())) {
      setAiErr(t('settings.aiFreeModelError'))
      return
    }
    setAiSaving(true)
    try {
      const res = await api.put(
        '/ai/settings',
        {
          provider: aiBaseUrl.trim() ? 'openai_compat' : 'heuristic',
          base_url: aiBaseUrl.trim(),
          api_key: aiApiKey.trim(),
          model: aiModel.trim(),
        },
        { timeout: 10000 }
      )
      if (res?.api_key_masked) setAiKeyMasked(res.api_key_masked)
      if (typeof res?.has_api_key === 'boolean') setAiHasKey(res.has_api_key)
      if (typeof res?.active === 'boolean') setAiActive(res.active)
      if (res?.provider) setAiProvider(res.provider)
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
      if (refreshUser) await refreshUser().catch(() => {})
      setTotpSetup(null)
      setTotpCode('')
      setTotpMsg(t('settings.totpActive'))
    } catch (err) {
      setTotpErr(err.message)
    }
  }

  async function copyTOTPSecret() {
    if (!totpSetup?.secret) return
    const ok = await copyToClipboard(totpSetup.secret)
    if (ok) setTotpMsg(t('common.copied'))
    else setTotpErr(t('common.copyError'))
  }

  const tabs = [
    { id: 'appearance', label: t('settings.tabAppearance'), icon: 'palette' },
    { id: 'security', label: t('settings.tabSecurity'), icon: 'security' },
    ...(isOwner ? [
      { id: 'ai', label: t('settings.tabAI'), icon: 'ai' },
      { id: 'server', label: t('settings.tabServer'), icon: 'dns' },
    ] : []),
  ]
  const activeDeviceCount = (devices || []).filter((d) => !d.revoked_at).length
  const deviceCountLabel = activeDeviceCount === 1
    ? t('settings.deviceCountOne')
    : t('settings.devicesCount', { count: activeDeviceCount })
  const aiUsesOpenCode = /opencode\.ai/i.test(aiBaseUrl)
  const aiUsesLegacyZen = /opencode\.ai\/zen(\/|$)/i.test(aiBaseUrl.trim())

  return (
    <div className="settings-view max-w-[1100px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 space-y-6">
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
                  <p className="text-xs text-on-surface-variant">{t('settings.totpQrHint')}</p>
                  <div className="flex flex-col sm:flex-row items-center sm:items-start gap-4">
                    <QRCode value={totpSetup.otpauth_url} size={168} label={t('settings.totpTitle')} />
                    <div className="flex-1 min-w-0 space-y-2 w-full">
                      <div className="text-[11px] font-semibold uppercase text-on-surface-variant">{t('settings.totpSecretLabel')}</div>
                      <div className="flex gap-2">
                        <code className="flex-1 min-w-0 px-3 py-2 rounded-lg bg-background border border-outline-variant font-mono text-xs text-on-surface break-all">
                          {totpSetup.secret}
                        </code>
                        <button
                          type="button"
                          onClick={copyTOTPSecret}
                          aria-label={t('settings.copySecret')}
                          className="min-w-[42px] min-h-[42px] px-3 rounded-lg border border-outline-variant text-on-surface hover:bg-surface-container flex items-center justify-center"
                        >
                          <span className="material-symbols-outlined text-[18px]">content_copy</span>
                        </button>
                      </div>
                      <div className="text-[11px] text-on-surface-variant break-all font-mono">{totpSetup.otpauth_url}</div>
                    </div>
                  </div>
                  <div className="flex gap-2">
                    <input
                      type="text"
                      inputMode="numeric"
                      maxLength={6}
                      value={totpCode}
                      onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
                      placeholder="000000"
                      aria-label={t('enroll.totpPlaceholder')}
                      className="flex-1 px-3 py-2 rounded-lg bg-background border border-outline-variant font-mono text-sm text-on-surface"
                    />
                    <button type="submit" className="px-4 py-2 rounded-lg bg-primary text-on-primary text-xs font-semibold">
                      {t('common.save')}
                    </button>
                  </div>
                </form>
              )}

              {totpErr && <p className="text-xs text-error">{totpErr}</p>}
              {totpMsg && <p className="text-xs text-success">{totpMsg}</p>}

              {isOwner && (
                <div className="pt-4 border-t border-outline-variant space-y-4">
                  <div className="flex items-start justify-between gap-3 flex-wrap">
                    <div className="flex items-center gap-2.5">
                      <div className="w-9 h-9 rounded-xl bg-primary/15 flex items-center justify-center">
                        <span className="material-symbols-outlined text-primary text-[19px]">devices</span>
                      </div>
                      <div>
                        <h3 className="text-sm font-semibold text-on-surface">{t('settings.devicesTitle')}</h3>
                        <p className="text-xs text-on-surface-variant">{t('settings.devicesSubtitle')}</p>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => navigate('/devices/enroll')}
                      className="min-h-[44px] px-4 py-2 rounded-xl border border-primary/40 text-primary text-xs font-semibold flex items-center gap-2"
                    >
                      <span className="material-symbols-outlined text-[18px]">qr_code_scanner</span>
                      {t('settings.enrollDeviceLink')}
                    </button>
                  </div>

                  <div className="flex items-center justify-between gap-2 flex-wrap">
                    <span className="text-xs font-semibold text-on-surface">{deviceCountLabel}</span>
                    {devicesLoading && <span className="text-xs text-on-surface-variant">{t('common.loading')}</span>}
                  </div>

                  {deviceError && <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">{deviceError}</p>}
                  {deviceMsg && <p className="text-xs text-success bg-success/10 border border-success/30 rounded-xl px-3 py-2">{deviceMsg}</p>}

                  {!devicesLoading && devices.length === 0 ? (
                    <div className="p-4 rounded-xl bg-surface-container-low border border-outline-variant text-xs text-on-surface-variant">
                      {t('settings.noDevices')}
                    </div>
                  ) : (
                    <div className="space-y-3">
                      {devices.map((dev) => {
                        const revoked = Boolean(dev.revoked_at)
                        const isThisDevice = getRegisteredDeviceId() === dev.id && !revoked
                        const capabilityList = Array.isArray(dev.capabilities) && dev.capabilities.length > 0
                          ? dev.capabilities
                          : Object.keys(CAPABILITY_META)
                        return (
                          <div
                            key={dev.id}
                            className={`p-4 rounded-2xl border space-y-3 ${
                              revoked
                                ? 'bg-surface-container-low/60 border-outline-variant'
                                : 'bg-surface-container-low border-outline-variant'
                            }`}
                          >
                            <div className="flex items-start justify-between gap-3 flex-wrap">
                              <div className="flex items-center gap-3 min-w-0">
                                <div className={`w-10 h-10 rounded-xl flex items-center justify-center flex-shrink-0 ${
                                  revoked ? 'bg-surface-container text-on-surface-variant' : 'bg-primary/15 text-primary'
                                }`}>
                                  <span className="material-symbols-outlined text-[21px]">smartphone</span>
                                </div>
                                <div className="min-w-0">
                                  <div className="flex items-center gap-2 flex-wrap">
                                    <span className="text-sm font-semibold text-on-surface break-words">{dev.name || dev.id}</span>
                                    <span className={`px-2 py-0.5 rounded-full text-[10px] font-semibold border ${
                                      revoked
                                        ? 'bg-surface-container text-on-surface-variant border-outline-variant'
                                        : 'bg-success-container/40 text-success border-success/30'
                                    }`}>
                                      {revoked ? t('settings.deviceRevoked') : t('settings.deviceActive')}
                                    </span>
                                    {isThisDevice && (
                                      <span className="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-primary/15 text-primary border border-primary/30">
                                        {t('settings.thisDevice')}
                                      </span>
                                    )}
                                  </div>
                                  <div className="text-[11px] font-mono text-on-surface-variant mt-0.5 break-all">{dev.id}</div>
                                </div>
                              </div>
                              {!revoked && (
                                <button
                                  type="button"
                                  onClick={() => setRevokeTarget(dev)}
                                  className="min-h-[40px] px-3.5 py-1.5 rounded-xl border border-error/40 text-error text-xs font-semibold flex items-center gap-1.5 hover:bg-error-container/20"
                                >
                                  <span className="material-symbols-outlined text-[17px]">link_off</span>
                                  {t('settings.unlinkDevice')}
                                </button>
                              )}
                            </div>

                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 pt-3 border-t border-outline-variant/70 text-[11px]">
                              <div>
                                <div className="text-on-surface-variant">{t('settings.deviceFingerprint')}</div>
                                <div className="font-mono text-on-surface break-all mt-0.5">{dev.fingerprint || '—'}</div>
                              </div>
                              <div>
                                <div className="text-on-surface-variant">{t('settings.deviceAlgorithm')}</div>
                                <div className="font-mono text-on-surface mt-0.5">{dev.public_key_algorithm || 'ECDSA P-256'}</div>
                              </div>
                              <div>
                                <div className="text-on-surface-variant">{t('settings.linkedAt')}</div>
                                <div className="text-on-surface mt-0.5">{formatDateTime(dev.created_at)}</div>
                              </div>
                              <div>
                                <div className="text-on-surface-variant">{t('settings.lastUsed')}</div>
                                <div className="text-on-surface mt-0.5">
                                  {dev.last_used_at ? formatDateTime(dev.last_used_at) : t('settings.neverUsed')}
                                </div>
                              </div>
                              <div>
                                <div className="text-on-surface-variant">{t('settings.approvalsSigned')}</div>
                                <div className="text-on-surface mt-0.5">{dev.approval_count || 0}</div>
                              </div>
                              {revoked && dev.revoked_at && (
                                <div>
                                  <div className="text-on-surface-variant">{t('settings.revokedAt')}</div>
                                  <div className="text-error mt-0.5">{formatDateTime(dev.revoked_at)}</div>
                                </div>
                              )}
                            </div>

                            <div className="space-y-1.5">
                              <div className="text-[10px] font-semibold uppercase text-on-surface-variant">{t('settings.deviceCapabilities')}</div>
                              <div className="flex flex-wrap gap-1.5">
                                {capabilityList.map((cap) => {
                                  const meta = CAPABILITY_META[cap] || { labelKey: '', icon: 'check_circle' }
                                  return (
                                    <span key={cap} className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-surface-container-lowest border border-outline-variant text-[10px] text-on-surface-variant">
                                      <span className="material-symbols-outlined text-[13px] text-primary">{meta.icon}</span>
                                      {meta.labelKey ? t(meta.labelKey) : cap}
                                    </span>
                                  )
                                })}
                              </div>
                            </div>
                          </div>
                        )
                      })}
                    </div>
                  )}
                </div>
              )}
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
                          onClick={() => { setAiBaseUrl(preset.url); setAiModels([]) }}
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
                    {aiUsesLegacyZen && (
                      <p className="text-[11px] text-tertiary bg-tertiary-container/20 border border-tertiary/30 rounded-xl px-3 py-2">
                        {t('settings.aiLegacyZenWarning')}
                      </p>
                    )}
                    {aiUsesOpenCode && !aiUsesLegacyZen && (
                      <p className="text-[11px] text-on-surface-variant">{t('settings.aiOpenCodeHint')}</p>
                    )}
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

                  {aiProvider === 'openai_compat' && aiHasKey && aiActive === false && (
                    <p className="text-xs text-tertiary bg-tertiary-container/20 border border-tertiary/30 rounded-xl px-3 py-2">
                      {t('settings.aiInactiveWarning')}
                    </p>
                  )}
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
                  <div className="text-sm font-mono text-on-surface mt-1 break-all">
                    {getApiEndpointLabel() || t('common.unknown')}
                  </div>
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

      <Modal
        open={Boolean(revokeTarget)}
        onClose={() => { if (!revoking) setRevokeTarget(null) }}
        title={t('settings.unlinkConfirmTitle')}
      >
        {revokeTarget && (
          <div className="space-y-4">
            <div className="p-3.5 rounded-xl bg-error-container/30 border border-error/40 flex items-start gap-3">
              <span className="material-symbols-outlined text-error text-[20px] mt-0.5">link_off</span>
              <div className="space-y-1.5">
                <p className="text-xs text-on-surface">
                  {t('settings.unlinkConfirmBody', { name: revokeTarget.name || revokeTarget.id })}
                </p>
                <p className="text-[11px] text-on-surface-variant">
                  {t('settings.unlinkNodeNote')}
                </p>
              </div>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                disabled={revoking}
                onClick={() => setRevokeTarget(null)}
                className="min-h-[44px] px-4 py-2 rounded-xl border border-outline-variant text-xs font-semibold text-on-surface hover:bg-surface-container disabled:opacity-50"
              >
                {t('common.cancel')}
              </button>
              <button
                type="button"
                disabled={revoking}
                onClick={handleRevokeDevice}
                className="min-h-[44px] px-4 py-2 rounded-xl bg-error text-on-error text-xs font-semibold hover:opacity-90 disabled:opacity-50"
              >
                {revoking ? t('settings.unlinking') : t('settings.unlinkDevice')}
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}
