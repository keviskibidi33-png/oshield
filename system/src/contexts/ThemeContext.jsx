import { createContext, useContext, useEffect, useState, useCallback } from 'react'

const STORAGE_KEY = 'ozyshield.theme'
const ThemeContext = createContext(null)

function resolveIsDark(theme) {
  if (theme === 'dark') return true
  if (theme === 'light') return false
  if (typeof window !== 'undefined' && window.matchMedia) {
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  return true
}

function applyThemeToDOM(theme) {
  const isDark = resolveIsDark(theme)
  const root = document.documentElement
  root.classList.toggle('dark', isDark)
  root.style.colorScheme = isDark ? 'dark' : 'light'
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta && typeof window !== 'undefined' && window.getComputedStyle) {
    const rgb = window.getComputedStyle(root).getPropertyValue('--color-surface').trim().split(/\s+/).map(Number)
    if (rgb.length === 3 && rgb.every(Number.isFinite)) {
      meta.setAttribute('content', `rgb(${rgb.join(', ')})`)
    }
  }
  return isDark
}

export function ThemeProvider({ children }) {
  const [theme, setThemeState] = useState(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY) || localStorage.getItem('theme')
      if (saved === 'dark' || saved === 'light' || saved === 'system') return saved
    } catch {
      // ignore storage failure
    }
    return 'system'
  })

  const [resolvedDark, setResolvedDark] = useState(() => resolveIsDark(theme))

  const setTheme = useCallback((next) => {
    if (next !== 'dark' && next !== 'light' && next !== 'system') return
    setThemeState(next)
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // ignore
    }
    setResolvedDark(applyThemeToDOM(next))
  }, [])

  useEffect(() => {
    setResolvedDark(applyThemeToDOM(theme))
    if (theme !== 'system' || !window.matchMedia) return undefined

    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => setResolvedDark(applyThemeToDOM('system'))
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [theme])

  return (
    <ThemeContext.Provider value={{ theme, setTheme, isDark: resolvedDark }}>
      {children}
    </ThemeContext.Provider>
  )
}

export function useTheme() {
  const ctx = useContext(ThemeContext)
  if (!ctx) throw new Error('useTheme must be used within ThemeProvider')
  return ctx
}
