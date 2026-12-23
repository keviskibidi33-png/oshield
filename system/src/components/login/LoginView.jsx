import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../../contexts/AuthContext'
import { useI18n } from '../../contexts/I18nContext'
import { useTheme } from '../../contexts/ThemeContext'
export function LoginView() {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const { login } = useAuth()
  const { t, lang, setLang } = useI18n()
  const { isDark, setTheme } = useTheme()
  const navigate = useNavigate()

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      await login(email, password)
      navigate('/', { replace: true })
    } catch (e) {
      if (e?.status === 401) setError(t('login.invalidCredentials'))
      else if (e?.status === 429) setError(t('login.tooManyAttempts'))
      else if (e?.message === 'API_BASE_URL_REQUIRED') setError(t('login.apiNotConfigured'))
      else setError(t('login.serverUnavailable'))
      setLoading(false)
    }
  }

  return (
    <div className="min-h-[100dvh] bg-background md:grid md:grid-cols-[minmax(0,1.08fr)_minmax(420px,.92fr)]">
      <section className="relative hidden min-h-[100dvh] overflow-hidden bg-[#1d302e] md:block">
        <img
          src="/images/ozyshield-peruvian-andes-dawn.jpg"
          alt={t('login.landscapeAlt')}
          className="absolute inset-0 h-full w-full object-cover object-center opacity-80"
        />
        <div className="absolute inset-0 bg-[linear-gradient(180deg,rgba(13,28,31,.15)_0%,rgba(13,28,31,.08)_42%,rgba(13,28,31,.88)_100%)]" />
        <div className="absolute inset-0 bg-[linear-gradient(90deg,rgba(13,28,31,.24),transparent_70%)]" />
        <div className="relative z-10 flex min-h-[100dvh] flex-col justify-between p-10 lg:p-14">
          <div className="flex items-center gap-3 text-white">
            <div className="grid h-10 w-10 place-items-center rounded-xl border border-white/25 bg-white/10 backdrop-blur-sm">
              <span className="material-symbols-outlined text-[21px]">security</span>
            </div>
            <div>
              <p className="font-display text-lg font-bold tracking-tight">OzyShield</p>
              <p className="text-[10px] uppercase tracking-[.2em] text-white/70">{t('login.brandDescriptor')}</p>
            </div>
          </div>
          <div className="max-w-xl pb-4 text-white">
            <p className="mb-5 flex items-center gap-2 text-[11px] font-semibold uppercase tracking-[.2em] text-[#c4d8c9]">
              <span className="h-px w-8 bg-[#c4d8c9]" /> {t('login.heroEyebrow')}
            </p>
            <h2 className="max-w-lg whitespace-pre-line text-4xl font-semibold leading-[1.08] tracking-[-.045em] lg:text-6xl">
              {t('login.heroTitle')}
            </h2>
            <p className="mt-5 max-w-md text-sm leading-6 text-white/75">
              {t('login.heroBody')}
            </p>
            <div className="mt-10 flex items-center gap-3 border-t border-white/20 pt-5 text-xs text-white/70">
              <span className="material-symbols-outlined text-[17px] text-[#c4d8c9]">verified_user</span>
              {t('login.heroFooter')}
            </div>
          </div>
          <p className="text-[10px] uppercase tracking-[.18em] text-white/55">OzyShield / {t('login.brandDescriptor')}</p>
        </div>
      </section>

      <section className="relative flex min-h-[100dvh] items-center justify-center overflow-hidden bg-background px-5 py-8 sm:px-10">
        <img src="/images/ozyshield-peruvian-andes-dawn.jpg" alt="" className="absolute inset-x-0 top-0 h-48 w-full object-cover object-center opacity-45 md:hidden" />
        <div className="pointer-events-none absolute inset-x-0 top-0 h-56 bg-gradient-to-b from-[#152a2d]/20 via-background/65 to-background md:hidden" />
        <div className="absolute right-5 top-5 z-10 flex items-center gap-1.5 sm:right-8 sm:top-8">
            <button
              type="button"
              onClick={() => setLang(lang === 'es' ? 'en' : 'es')}
              className="min-h-10 rounded-lg border border-outline-variant/80 bg-surface-container-lowest/80 px-3 text-xs font-semibold text-on-surface-variant hover:bg-surface-container"
            >
              {lang.toUpperCase()}
            </button>
            <button
              type="button"
              onClick={() => setTheme(isDark ? 'light' : 'dark')}
              aria-label={t('nav.appearance')}
              className="flex min-h-10 min-w-10 items-center justify-center rounded-lg border border-outline-variant/80 bg-surface-container-lowest/80 text-on-surface-variant hover:bg-surface-container"
            >
              <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
                {isDark ? 'light_mode' : 'dark_mode'}
              </span>
            </button>
          </div>

        <div className="relative z-[1] w-full max-w-[390px] py-16">
          <div className="mb-9 flex items-center gap-3 md:hidden">
            <div className="grid h-10 w-10 place-items-center rounded-xl border border-primary/20 bg-primary/10">
              <span className="material-symbols-outlined text-primary">security</span>
            </div>
            <div>
              <p className="font-display text-lg font-bold tracking-tight text-on-surface">OzyShield</p>
              <p className="text-[10px] uppercase tracking-[.17em] text-on-surface-variant">{t('login.mobileDescriptor')}</p>
            </div>
          </div>
          <p className="mb-3 text-[10px] font-semibold uppercase tracking-[.2em] text-primary">{t('login.eyebrow')}</p>
          <h1 className="text-3xl font-bold tracking-[-.04em] text-on-surface">{t('login.title')}</h1>
          <p className="mb-8 mt-2 max-w-sm text-sm leading-6 text-on-surface-variant">{t('login.subtitle')}</p>

          {error && (
            <div role="alert" className="mb-5 flex items-start gap-2.5 border-l-2 border-error/60 pl-3 text-sm font-semibold text-error">
              <span className="material-symbols-outlined mt-0.5 text-[17px]" aria-hidden="true">error</span>
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-5">
            <div>
              <label className="mb-2 block text-xs font-semibold text-on-surface" htmlFor="login-email">
                {t('login.email')}
              </label>
              <input
                id="login-email"
                type="email"
                autoComplete="username"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                className="min-h-[50px] w-full rounded-xl border border-outline-variant bg-surface-container-lowest px-4 text-sm text-on-surface outline-none placeholder:text-on-surface-variant/60 focus:border-primary"
                autoFocus
              />
            </div>
            <div>
              <label className="mb-2 block text-xs font-semibold text-on-surface" htmlFor="login-password">
                {t('login.password')}
              </label>
              <input
                id="login-password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                className="min-h-[50px] w-full rounded-xl border border-outline-variant bg-surface-container-lowest px-4 text-sm text-on-surface outline-none focus:border-primary"
              />
            </div>
            <button
              type="submit"
              disabled={loading}
              className="mt-1 flex min-h-[50px] w-full items-center justify-center gap-2 rounded-xl bg-primary px-4 py-3 text-sm font-semibold text-on-primary shadow-[0_6px_18px_rgba(24,91,82,.16)] hover:bg-primary/90 disabled:cursor-wait disabled:opacity-60"
            >
              {loading && <span className="material-symbols-outlined animate-spin text-[18px]" aria-hidden="true">progress_activity</span>}
              {loading ? t('login.signingIn') : t('login.submit')}
            </button>
          </form>
          <div className="mt-8 flex items-center gap-2 border-t border-outline-variant/65 pt-5 text-[11px] font-semibold text-on-surface-variant">
            <span className="material-symbols-outlined text-[16px] text-primary" aria-hidden="true">lock</span>
            <span>{t('login.protectedAccess')}</span>
          </div>
        </div>
      </section>
    </div>
  )
}
