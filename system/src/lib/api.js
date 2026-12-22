import { Capacitor } from '@capacitor/core'

const DEFAULT_TAILNET_SERVER = 'https://ubuntu-geofal.tailcbb84a.ts.net/v1'
const DEFAULT_PVE_BREAKGLASS = 'https://pve.tailcbb84a.ts.net:8443'

export function getApiBase() {
  const override = localStorage.getItem('ozyshield_server_url')
  if (override) return override.replace(/\/+$/, '')
  if (import.meta.env.VITE_API_BASE_URL) return import.meta.env.VITE_API_BASE_URL.replace(/\/+$/, '')
  if (Capacitor.isNativePlatform()) return DEFAULT_TAILNET_SERVER
  return '/v1'
}

export function getBreakglassBase() {
  return (localStorage.getItem('ozyshield_pve_url') || import.meta.env.VITE_PVE_BREAKGLASS_URL || DEFAULT_PVE_BREAKGLASS).replace(/\/+$/, '')
}

function getAccessToken() {
  return localStorage.getItem('ozyshield_access_token') || ''
}

function getRefreshToken() {
  return localStorage.getItem('ozyshield_refresh_token') || ''
}

export function setSessionTokens(accessToken, refreshToken) {
  if (accessToken) localStorage.setItem('ozyshield_access_token', accessToken)
  if (refreshToken) localStorage.setItem('ozyshield_refresh_token', refreshToken)
}

export function clearSessionTokens() {
  localStorage.removeItem('ozyshield_access_token')
  localStorage.removeItem('ozyshield_refresh_token')
}

async function fetchWithTimeout(url, options = {}, timeoutMs = 4000) {
  const rawTimeout = typeof timeoutMs === 'object' && timeoutMs !== null ? timeoutMs.timeout : timeoutMs
  const ms = Number.isFinite(Number(rawTimeout)) && Number(rawTimeout) > 0 ? Number(rawTimeout) : 4000
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), ms)
  try {
    return await fetch(url, { ...options, signal: controller.signal })
  } finally {
    clearTimeout(timer)
  }
}

let refreshPromise = null

async function tryRefresh() {
  if (refreshPromise) return refreshPromise
  const rt = getRefreshToken()
  if (!rt) return false

  refreshPromise = (async () => {
    try {
      const r = await fetchWithTimeout(`${getApiBase()}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: rt }),
      }, 4000)
      if (!r.ok) {
        clearSessionTokens()
        return false
      }
      const data = await r.json()
      setSessionTokens(data.access_token, data.refresh_token)
      return true
    } catch {
      return false
    } finally {
      refreshPromise = null
    }
  })()

  return refreshPromise
}

function emitServerUnreachable() {
  if (typeof window !== 'undefined' && typeof window.dispatchEvent === 'function') {
    window.dispatchEvent(new CustomEvent('ozyshield:server-unreachable'))
  }
}

async function request(method, path, body, retry = true, timeoutMs = 4000) {
  const token = getAccessToken()
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`

  let r
  try {
    r = await fetchWithTimeout(`${getApiBase()}${path}`, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }, timeoutMs)
  } catch (err) {
    emitServerUnreachable()
    throw err
  }

  if (r.status === 401 && retry && path !== '/auth/login' && path !== '/auth/refresh') {
    const refreshed = await tryRefresh()
    if (refreshed) return request(method, path, body, false, timeoutMs)
  }

  if (!r.ok) {
    let errMsg = `${method} ${path} failed: ${r.status}`
    let errCode = ''
    try {
      const errJson = await r.json()
      if (errJson?.error) errMsg = errJson.error
      if (errJson?.code) errCode = errJson.code
    } catch {
      // ignore non-json error body
    }
    const err = new Error(errMsg)
    err.status = r.status
    if (errCode) err.code = errCode
    throw err
  }
  return r.json()
}

export const api = {
  get: (path, timeoutMs) => request('GET', path, undefined, true, timeoutMs),
  post: (path, body, timeoutMs) => request('POST', path, body, true, timeoutMs),
  put: (path, body, timeoutMs) => request('PUT', path, body, true, timeoutMs),
  del: (path, timeoutMs) => request('DELETE', path, undefined, true, timeoutMs),
}

export async function checkServerHealth(timeoutMs = 4000) {
  try {
    const r = await fetchWithTimeout(`${getApiBase()}/health`, { method: 'GET' }, timeoutMs)
    return r.ok
  } catch {
    return false
  }
}

export const pveContingencyApi = {
  async getStatus() {
    const r = await fetchWithTimeout(`${getBreakglassBase()}/status`, { method: 'GET' }, 4000)
    if (!r.ok) throw new Error(`pve status failed: ${r.status}`)
    return r.json()
  },
  async sendAction({ payload_b64, sig_b64, totp_code }) {
    const r = await fetchWithTimeout(`${getBreakglassBase()}/action`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ payload_b64, sig_b64, totp_code }),
    }, 8000)
    if (!r.ok) {
      let msg = `pve action failed: ${r.status}`
      try {
        const j = await r.json()
        if (j?.error) msg = j.error
      } catch {}
      throw new Error(msg)
    }
    return r.json()
  },
}
