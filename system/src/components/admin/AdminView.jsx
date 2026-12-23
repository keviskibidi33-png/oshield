import { useCallback, useEffect, useState } from 'react'
import { useAuth } from '../../contexts/AuthContext'
import { useI18n } from '../../contexts/I18nContext'
import { api } from '../../lib/api'
import { sanitizeSensitiveText } from '../../lib/sanitize'

function recordsOf(value) {
  if (Array.isArray(value)) return value
  if (Array.isArray(value?.users)) return value.users
  if (Array.isArray(value?.events)) return value.events
  if (Array.isArray(value?.items)) return value.items
  return []
}

function safeField(value) {
  return sanitizeSensitiveText(typeof value === 'string' ? value : value == null ? '' : String(value))
}

export function AdminView() {
  const { isOwner, config } = useAuth()
  const { t, formatDateTime } = useI18n()
  const [tab, setTab] = useState('users')
  const [users, setUsers] = useState(null)
  const [audit, setAudit] = useState(null)
  const [userError, setUserError] = useState('')
  const [auditError, setAuditError] = useState('')
  const [busy, setBusy] = useState(false)
  const [creating, setCreating] = useState(false)
  const [createError, setCreateError] = useState('')
  const [createSuccess, setCreateSuccess] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  const load = useCallback(async () => {
    setBusy(true)
    const [userResult, auditResult] = await Promise.allSettled([api.get('/users'), api.get('/audit')])
    if (userResult.status === 'fulfilled') {
      setUsers(recordsOf(userResult.value))
      setUserError('')
    } else setUserError(userResult.reason?.message || t('admin.usersError'))
    if (auditResult.status === 'fulfilled') {
      setAudit(recordsOf(auditResult.value))
      setAuditError('')
    } else setAuditError(auditResult.reason?.message || t('admin.auditError'))
    setBusy(false)
  }, [t])

  async function createMember(event) {
    event.preventDefault()
    setCreateError('')
    setCreateSuccess('')
    if (password.length < 10) {
      setCreateError(t('admin.passwordTooShort'))
      return
    }
    setCreating(true)
    try {
      await api.post('/users', { name: name.trim(), email: email.trim(), password, role: 'member' })
      setName('')
      setEmail('')
      setPassword('')
      setCreateSuccess(t('admin.created'))
      await load()
    } catch (e) {
      setCreateError(e.message || t('admin.createError'))
    } finally {
      setCreating(false)
    }
  }

  useEffect(() => {
    if (isOwner) load()
  }, [isOwner, load])

  if (!isOwner) return <div className="mx-auto max-w-3xl p-5 text-sm text-on-surface-variant">{t('admin.ownerOnly')}</div>

  const items = tab === 'users' ? users : audit
  const error = tab === 'users' ? userError : auditError
  const unavailable = items === null && !error

  return (
    <div className="admin-view mx-auto max-w-[1120px] space-y-6 pb-12">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-outline-variant/70 pb-5">
        <div>
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-[.16em] text-primary">{t('admin.eyebrow')}</p>
          <h1 className="text-2xl font-extrabold text-on-surface md:text-3xl">{t('admin.title')}</h1>
          <p className="mt-1 text-sm text-on-surface-variant">{t('admin.subtitle')}</p>
        </div>
        <button type="button" onClick={load} disabled={busy} className="min-h-[44px] rounded-xl border border-outline-variant bg-surface-container-lowest px-4 text-sm font-semibold text-on-surface disabled:opacity-60">
          {busy ? t('common.loading') : t('common.refresh')}
        </button>
      </header>

      <div role="tablist" aria-label={t('admin.title')} className="flex w-fit gap-1 rounded-xl border border-outline-variant bg-surface-container p-1">
        {[
          ['users', t('admin.users')],
          ['audit', t('admin.audit')],
        ].map(([id, label]) => (
          <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)} className={`min-h-[40px] rounded-lg px-4 text-sm font-semibold ${tab === id ? 'bg-surface-container-lowest text-primary shadow-sm' : 'text-on-surface-variant'}`}>
            {label}
          </button>
        ))}
      </div>

      {error && (
        <div role="alert" className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-error/40 bg-error-container/40 px-4 py-3 text-sm text-on-error-container">
          <span>{error}</span><button type="button" onClick={load} className="font-semibold underline underline-offset-2">{t('common.retry')}</button>
        </div>
      )}

      {tab === 'users' && config?.registration_enabled && (
        <form onSubmit={createMember} className="border-b border-outline-variant/80 py-4 md:py-5">
          <div className="mb-4 flex items-start justify-between gap-3">
            <div>
              <h2 className="text-base font-bold text-on-surface">{t('admin.createMember')}</h2>
              <p className="mt-1 text-xs text-on-surface-variant">{t('admin.memberRoleOnly')}</p>
            </div>
            <span className="rounded-full border border-primary/30 bg-primary/10 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wide text-primary">{t('admin.registrationEnabled')}</span>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <label className="space-y-1.5 text-xs font-semibold text-on-surface">
              <span>{t('admin.name')}</span>
              <input value={name} onChange={(event) => setName(event.target.value)} autoComplete="name" required className="min-h-[44px] w-full rounded-xl border border-outline-variant bg-background px-3 text-sm font-normal focus:border-primary focus:outline-none" />
            </label>
            <label className="space-y-1.5 text-xs font-semibold text-on-surface">
              <span>{t('admin.email')}</span>
              <input type="email" value={email} onChange={(event) => setEmail(event.target.value)} autoComplete="email" required className="min-h-[44px] w-full rounded-xl border border-outline-variant bg-background px-3 text-sm font-normal focus:border-primary focus:outline-none" />
            </label>
            <label className="space-y-1.5 text-xs font-semibold text-on-surface">
              <span>{t('admin.initialPassword')}</span>
              <input type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" minLength={10} required className="min-h-[44px] w-full rounded-xl border border-outline-variant bg-background px-3 text-sm font-normal focus:border-primary focus:outline-none" />
            </label>
          </div>
          {(createError || createSuccess) && <p role={createError ? 'alert' : 'status'} className={`mt-3 text-xs ${createError ? 'text-error' : 'text-success'}`}>{createError || createSuccess}</p>}
          <button type="submit" disabled={creating} className="mt-4 min-h-[44px] rounded-xl bg-primary px-4 text-sm font-semibold text-on-primary disabled:opacity-60">{creating ? t('common.saving') : t('admin.createAction')}</button>
        </form>
      )}
      {tab === 'users' && config && !config.registration_enabled && (
        <p className="rounded-xl border border-outline-variant bg-surface-container-low px-4 py-3 text-xs text-on-surface-variant">{t('admin.registrationDisabled')}</p>
      )}

      {unavailable ? (
        <div className="space-y-3" aria-label={t('common.loading')}>
          {[0, 1, 2].map((id) => <div key={id} className="h-16 animate-pulse rounded-xl border border-outline-variant bg-surface-container-low" />)}
        </div>
      ) : !items ? null : items.length === 0 ? (
        <div className="rounded-2xl border border-outline-variant bg-surface-container-lowest p-10 text-center text-sm text-on-surface-variant">{t('admin.empty')}</div>
      ) : tab === 'users' ? (
        <section className="overflow-hidden border-y border-outline-variant/80" aria-label={t('admin.users')}>
          <div className="hidden grid-cols-[minmax(180px,1.2fr)_minmax(200px,1.5fr)_120px_120px] gap-4 border-b border-outline-variant bg-surface-container-low px-5 py-3 text-[11px] font-semibold uppercase tracking-wide text-on-surface-variant md:grid">
            <span>{t('admin.name')}</span><span>{t('admin.email')}</span><span>{t('admin.role')}</span><span>{t('admin.totp')}</span>
          </div>
          {items.map((user, index) => (
            <div key={user.id || user.email || index} className="grid gap-2 border-b border-outline-variant/70 p-4 last:border-0 md:grid-cols-[minmax(180px,1.2fr)_minmax(200px,1.5fr)_120px_120px] md:items-center md:gap-4 md:px-5">
              <span className="font-semibold text-on-surface">{safeField(user.name) || '—'}</span>
              <span className="break-all text-sm text-on-surface-variant">{safeField(user.email) || '—'}</span>
              <span className="text-xs font-semibold uppercase text-primary">{safeField(user.role) || '—'}</span>
              <span className="text-xs text-on-surface-variant">{user.totp_enabled ? t('admin.enabled') : t('admin.disabled')}</span>
            </div>
          ))}
        </section>
      ) : (
        <section className="space-y-2" aria-label={t('admin.audit')}>
          {items.map((entry, index) => {
            const at = entry.ts
            const event = entry.event
            const actor = [entry.actor_type, entry.actor_id].filter(Boolean).join(' / ')
            const resource = [entry.target_type, entry.target_id].filter(Boolean).join(' / ')
            return (
              <article key={entry.seq ?? `${at || ''}-${index}`} className="grid gap-3 border-b border-outline-variant/75 py-4 sm:grid-cols-[minmax(50px,.4fr)_minmax(130px,1fr)_minmax(130px,1fr)_minmax(160px,1.2fr)_minmax(140px,1fr)] sm:items-center">
                <span className="font-mono text-xs text-on-surface-variant">{entry.seq ?? '—'}</span>
                <time className="font-mono text-xs text-on-surface-variant">{at ? formatDateTime(at) : '—'}</time>
                <span className="text-sm font-semibold text-on-surface">{safeField(event) || t('admin.eventUnknown')}</span>
                <span className="break-all text-xs text-on-surface-variant">{safeField(actor) || '—'}</span>
                <span className="break-all font-mono text-xs text-primary">{safeField(resource) || '—'}</span>
              </article>
            )
          })}
        </section>
      )}
      <p className="text-xs text-on-surface-variant">{t('admin.readOnlyNote')}</p>
    </div>
  )
}
