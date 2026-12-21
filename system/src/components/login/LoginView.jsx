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
  const { theme, setTheme } = useTheme()
  const navigate = useNavigate()

  const handleSubmit = async (e) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      await login(email, password)
      navigate('/', { replace: true })
    } catch {
      setError(t('login.invalidCredentials'))
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen bg-background flex flex-col items-center justify-center px-4 py-8">
      <div className="w-full max-w-sm">
        <div className="flex items-center justify-between mb-6">
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-xl bg-primary/15 flex items-center justify-center border border-primary/30">
              <span className="material-symbols-outlined text-primary" style={{ fontVariationSettings: "'FILL' 1" }}>security</span>
            </div>
            <div>
              <h1 className="text-xl font-bold text-on-surface tracking-tight">OzyShield</h1>
              <p className="text-xs text-on-surface-variant">HITL Infrastructure Monitor</p>
            </div>
          </div>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => setLang(lang === 'es' ? 'en' : 'es')}
              className="px-2.5 py-1.5 rounded-lg text-xs font-semibold bg-surface-container text-on-surface border border-outline-variant hover:bg-surface-container-high"
            >
              {lang.toUpperCase()}
            </button>
            <button
              type="button"
              onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
              aria-label={t('nav.appearance')}
              className="p-1.5 rounded-lg bg-surface-container text-on-surface border border-outline-variant hover:bg-surface-container-high flex items-center justify-center"
            >
              <span className="material-symbols-outlined text-[18px]">
                {theme === 'light' ? 'dark_mode' : 'light_mode'}
              </span>
            </button>
          </div>
        </div>

        <div className="tonal-card rounded-2xl p-6">
          <h2 className="text-base font-semibold text-on-surface mb-1">{t('login.title')}</h2>
          <p className="text-xs text-on-surface-variant mb-5">{t('login.subtitle')}</p>

          {error && (
            <div className="mb-4 px-3 py-2 rounded-lg bg-error-container/40 border border-error/30 text-error text-xs">
              {error}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            <div>
              <label className="text-xs text-on-surface-variant font-medium block mb-1.5" htmlFor="login-email">
                {t('login.email')}
              </label>
              <input
                id="login-email"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                className="w-full bg-background border border-outline-variant text-on-surface rounded-lg px-3 py-2.5 text-sm focus:border-primary focus:ring-1 focus:ring-primary outline-none transition-all"
                placeholder="owner@domain"
                autoFocus
              />
            </div>
            <div>
              <label className="text-xs text-on-surface-variant font-medium block mb-1.5" htmlFor="login-password">
                {t('login.password')}
              </label>
              <input
                id="login-password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                className="w-full bg-background border border-outline-variant text-on-surface rounded-lg px-3 py-2.5 text-sm focus:border-primary focus:ring-1 focus:ring-primary outline-none transition-all"
                placeholder="••••••••••••"
              />
            </div>
            <button
              type="submit"
              disabled={loading}
              className="w-full min-h-[44px] bg-primary text-on-primary font-semibold py-2.5 rounded-xl text-sm hover:opacity-90 transition-opacity disabled:opacity-50"
            >
              {loading ? t('login.signingIn') : t('login.submit')}
            </button>
          </form>
        </div>
      </div>
    </div>
  )
}
