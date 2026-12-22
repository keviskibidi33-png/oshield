import { createContext, useContext, useState, useCallback, useEffect } from 'react'
import { api, clearSessionTokens, setSessionTokens } from '../lib/api'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [config, setConfig] = useState(null)
  const [loading, setLoading] = useState(true)
  const [token, setToken] = useState(() => localStorage.getItem('ozyshield_access_token'))

  useEffect(() => {
    api.get('/config')
      .then(setConfig)
      .catch(() => setConfig({ registration_enabled: false, default_role: 'member' }))
  }, [])

  useEffect(() => {
    if (token) {
      api.get('/users/me')
        .then(setUser)
        .catch(() => {
          setUser(null)
          setToken(null)
          clearSessionTokens()
        })
        .finally(() => setLoading(false))
    } else {
      setLoading(false)
    }
  }, [token])

  const login = useCallback(async (email, password) => {
    const res = await api.post('/auth/login', { email, password })
    setSessionTokens(res.access_token, res.refresh_token)
    setToken(res.access_token)
    setUser(res.user)
    return res.user
  }, [])

  const logout = useCallback(async () => {
    const rt = localStorage.getItem('ozyshield_refresh_token')
    try {
      if (rt) await api.post('/auth/logout', { refresh_token: rt })
    } catch {
      // ignore network failure on logout
    }
    setUser(null)
    setToken(null)
    clearSessionTokens()
  }, [])

  const refreshUser = useCallback(async () => {
    const fresh = await api.get('/users/me')
    setUser(fresh)
    return fresh
  }, [])

  const isOwner = user?.role === 'owner'
  const isAdmin = isOwner

  const canEdit = useCallback(() => isOwner, [isOwner])

  return (
    <AuthContext.Provider value={{ user, config, loading, token, login, logout, refreshUser, isOwner, isAdmin, canEdit }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
