import { createContext, useContext, useState, useCallback, useEffect } from 'react'
import es from '../i18n/es.json'
import en from '../i18n/en.json'

const DICTS = { es, en }
const STORAGE_KEY = 'ozyshield.lang'
const I18nContext = createContext(null)

function getByPath(obj, path) {
  return path.split('.').reduce((acc, part) => (acc && acc[part] !== undefined ? acc[part] : undefined), obj)
}

function detectInitialLang() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved === 'es' || saved === 'en') return saved
  } catch {
    // ignore
  }
  if (typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('es')) {
    return 'es'
  }
  return 'es'
}

export function I18nProvider({ children }) {
  const [lang, setLangState] = useState(detectInitialLang)

  const setLang = useCallback((next) => {
    if (next !== 'es' && next !== 'en') return
    setLangState(next)
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // ignore
    }
  }, [])

  useEffect(() => {
    document.documentElement.lang = lang
  }, [lang])

  const t = useCallback((key, vars = {}) => {
    let val = getByPath(DICTS[lang], key)
    if (val === undefined) val = getByPath(DICTS.en, key)
    if (val === undefined) return key
    if (typeof val !== 'string') return String(val)
    return val.replace(/\{\{(\w+)\}\}/g, (_, k) => (vars[k] !== undefined ? String(vars[k]) : `{{${k}}}`))
  }, [lang])

  const formatRelativeTime = useCallback((dateInput) => {
    if (!dateInput) return '—'
    const diffSec = Math.round((new Date(dateInput).getTime() - Date.now()) / 1000)
    const rtf = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' })
    const abs = Math.abs(diffSec)
    if (abs < 60) return rtf.format(diffSec, 'second')
    const diffMin = Math.round(diffSec / 60)
    if (Math.abs(diffMin) < 60) return rtf.format(diffMin, 'minute')
    const diffHr = Math.round(diffMin / 60)
    if (Math.abs(diffHr) < 24) return rtf.format(diffHr, 'hour')
    return rtf.format(Math.round(diffHr / 24), 'day')
  }, [lang])

  const formatDateTime = useCallback((dateInput) => {
    if (!dateInput) return '—'
    return new Intl.DateTimeFormat(lang, {
      dateStyle: 'short',
      timeStyle: 'medium',
    }).format(new Date(dateInput))
  }, [lang])

  return (
    <I18nContext.Provider value={{ lang, setLang, t, formatRelativeTime, formatDateTime }}>
      {children}
    </I18nContext.Provider>
  )
}

export function useI18n() {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18n must be used within I18nProvider')
  return ctx
}
