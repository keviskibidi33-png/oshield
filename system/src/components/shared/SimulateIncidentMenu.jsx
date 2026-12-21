import { useState, useRef, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../../lib/api'
import { useAuth } from '../../contexts/AuthContext'
import { useI18n } from '../../contexts/I18nContext'

const SCENARIOS = [
  { id: 'supabase_auth_down', icon: 'lock_clock', key: 'simulate.scenarios.supabase_auth_down' },
  { id: 'disk_critical', icon: 'hard_drive', key: 'simulate.scenarios.disk_critical' },
  { id: 'postgres_lock', icon: 'database', key: 'simulate.scenarios.postgres_lock' },
]

export function SimulateIncidentMenu({ onSimulated, className = '' }) {
  const { isOwner } = useAuth()
  const { t } = useI18n()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [busyScenario, setBusyScenario] = useState(null)
  const [error, setError] = useState('')
  const menuRef = useRef(null)

  useEffect(() => {
    const close = (e) => {
      if (menuRef.current && !menuRef.current.contains(e.target)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [])

  if (!isOwner) return null

  const handleSimulate = async (scenarioId) => {
    setBusyScenario(scenarioId)
    setError('')
    try {
      const res = await api.post(
        '/incidents/simulate',
        { scenario: scenarioId },
        { timeout: 30000 }
      )
      setOpen(false)
      if (onSimulated) onSimulated(res)
      if (res?.id) {
        navigate(`/incidents/${res.id}`)
      }
    } catch (err) {
      setError(err.message || t('simulate.error'))
    } finally {
      setBusyScenario(null)
    }
  }

  return (
    <div className={`relative ${className}`} ref={menuRef}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        disabled={Boolean(busyScenario)}
        className="min-h-[44px] px-3.5 py-2 rounded-xl bg-surface-container-low border border-outline-variant text-on-surface text-xs md:text-sm font-semibold flex items-center gap-2 hover:bg-surface-container transition-colors disabled:opacity-50"
      >
        <span className="material-symbols-outlined text-[18px] text-warning">science</span>
        <span>{busyScenario ? t('simulate.running') : t('simulate.button')}</span>
        <span className="material-symbols-outlined text-[16px] text-on-surface-variant">expand_more</span>
      </button>

      {open && (
        <div className="absolute right-0 mt-2 w-72 rounded-2xl bg-surface-container-lowest border border-outline-variant shadow-xl z-40 p-2 space-y-1">
          <div className="px-2.5 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-on-surface-variant">
            {t('simulate.menuTitle')}
          </div>
          {SCENARIOS.map((sc) => (
            <button
              key={sc.id}
              type="button"
              disabled={Boolean(busyScenario)}
              onClick={() => handleSimulate(sc.id)}
              className="w-full min-h-[44px] px-2.5 py-2 rounded-xl text-left flex items-center gap-2.5 hover:bg-surface-container transition-colors disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-[18px] text-warning flex-shrink-0">{sc.icon}</span>
              <span className="text-xs font-medium text-on-surface flex-1">{t(sc.key)}</span>
              {busyScenario === sc.id && (
                <span className="material-symbols-outlined text-[16px] animate-spin text-primary">progress_activity</span>
              )}
            </button>
          ))}
          {error && (
            <p className="px-2.5 py-1.5 text-[11px] text-error bg-error/10 rounded-lg">{error}</p>
          )}
        </div>
      )}
    </div>
  )
}
