import { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../contexts/AuthContext'
import { useTheme } from '../../contexts/ThemeContext'
import { useI18n } from '../../contexts/I18nContext'
import { api, getApiBase } from '../../lib/api'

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

  useEffect(() => {
    if (tab === 'security' && isOwner) {
      api.get('/devices').then((d) => setDevices(d || [])).catch(() => setDevices([]))
    }
  }, [tab, isOwner])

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
    ...(isOwner ? [{ id: 'server', label: t('settings.tabServer'), icon: 'dns' }] : []),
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
            <span className="material-symbols-outlined text-[16px]">{item.icon}</span>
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
              <span className="material-symbols-outlined text-[18px]">{item.icon}</span>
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
