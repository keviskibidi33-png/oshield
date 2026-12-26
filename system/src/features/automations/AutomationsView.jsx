import { useCallback, useMemo, useState } from 'react'
import { api } from '../../lib/api'
import { usePolling } from '../../hooks/useApi'
import { useI18n } from '../../contexts/I18nContext'
import { Modal } from '../../components/shared/Modal'
import { Badge } from '../../components/shared/Badge'
import { FormattedMessage } from '../../components/shared/FormattedMessage'
import { Toast } from '../../components/shared/Toast'
import { sanitizeSensitiveText } from '../../lib/sanitize'

const EMPTY_FORM = {
  name: '',
  prompt: '',
  frequency: 'daily',
  time: '09:00',
  weekday: '1',
  customSchedule: '30 12 * * *',
  timezone: 'America/Lima',
  scope_node_id: '',
  model: 'auto',
  enabled: true,
  notify_push: true,
  notify_email: false,
  email_to: '',
}

const WEEKDAYS = [
  { value: '1', key: 'monday' },
  { value: '2', key: 'tuesday' },
  { value: '3', key: 'wednesday' },
  { value: '4', key: 'thursday' },
  { value: '5', key: 'friday' },
  { value: '6', key: 'saturday' },
  { value: '0', key: 'sunday' },
]

function scheduleToCron(form) {
  if (form.frequency === 'custom') return form.customSchedule.trim()
  const [rawH, rawM] = (form.time || '09:00').split(':')
  const h = Number(rawH)
  const m = Number(rawM)
  if (Number.isNaN(h) || Number.isNaN(m)) return form.customSchedule.trim()
  if (form.frequency === 'hourly') return `${m} * * * *`
  if (form.frequency === 'weekly') return `${m} ${h} * * ${form.weekday}`
  return `${m} ${h} * * *`
}

function parseSchedule(schedule) {
  const parts = String(schedule || '').trim().split(/\s+/)
  if (parts.length !== 5) return { frequency: 'custom', time: '09:00', weekday: '1', customSchedule: schedule || '' }
  const [min, hour, dom, month, dow] = parts
  const numericMin = /^\d+$/.test(min)
  const numericHour = /^\d+$/.test(hour)
  if (numericMin && hour === '*' && dom === '*' && month === '*' && dow === '*') {
    return { frequency: 'hourly', time: `00:${min.padStart(2, '0')}`, weekday: '1', customSchedule: schedule }
  }
  if (numericMin && numericHour && dom === '*' && month === '*') {
    const time = `${hour.padStart(2, '0')}:${min.padStart(2, '0')}`
    if (dow === '*') return { frequency: 'daily', time, weekday: '1', customSchedule: schedule }
    if (/^\d$/.test(dow)) return { frequency: 'weekly', time, weekday: dow, customSchedule: schedule }
  }
  return { frequency: 'custom', time: '09:00', weekday: '1', customSchedule: schedule || '' }
}

function formatScheduleLabel(auto, t) {
  if (auto.frequency === 'daily') return `${t('automations.daily')} ${auto.time}`
  if (auto.frequency === 'weekly') return `${t('automations.weekly')} ${auto.weekday} ${auto.time}`
  if (auto.frequency === 'hourly') return `${t('automations.hourly')} :${String(auto.time || '00:00').slice(-2)}`
  return auto.customSchedule || auto.schedule
}

function statusVariant(status) {
  if (status === 'completed') return 'ok'
  if (status === 'failed') return 'critical'
  if (status === 'running') return 'warning'
  return 'default'
}

export function AutomationsView() {
  const { t, formatRelativeTime, formatDateTime } = useI18n()
  const fetchAutomations = useCallback(() => api.get('/automations'), [])
  const fetchNodes = useCallback(() => api.get('/nodes'), [])
  const { data: automations, loading, error, refetch } = usePolling(fetchAutomations, 5000)
  const { data: nodes } = usePolling(fetchNodes, 15000)

  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState(null)
  const [form, setForm] = useState(EMPTY_FORM)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState('')
  const [busyId, setBusyId] = useState('')
  const [reports, setReports] = useState(null)

  const nodeOptions = useMemo(() => (Array.isArray(nodes) ? nodes : []), [nodes])
  const list = useMemo(() => (Array.isArray(automations) ? automations : []), [automations])

  function openCreate() {
    setEditing(null)
    setForm({ ...EMPTY_FORM })
    setFormError('')
    setFormOpen(true)
  }

  function openEdit(auto) {
    const parsed = parseSchedule(auto.schedule)
    setEditing(auto)
    setForm({
      ...EMPTY_FORM,
      name: auto.name || '',
      prompt: auto.prompt || '',
      frequency: parsed.frequency,
      time: parsed.time,
      weekday: parsed.weekday,
      customSchedule: parsed.customSchedule,
      timezone: auto.timezone || 'America/Lima',
      scope_node_id: auto.scope_node_id || '',
      model: auto.model || 'auto',
      enabled: auto.enabled !== false,
      notify_push: auto.notify_push !== false,
      notify_email: Boolean(auto.notify_email),
      email_to: auto.email_to || '',
    })
    setFormError('')
    setFormOpen(true)
  }

  async function saveAutomation(event) {
    event.preventDefault()
    if (saving) return
    setFormError('')
    const schedule = scheduleToCron(form)
    const payload = {
      name: form.name.trim(),
      prompt: form.prompt.trim(),
      schedule,
      timezone: form.timezone,
      scope_node_id: form.scope_node_id,
      model: form.model || 'auto',
      enabled: form.enabled,
      notify_push: form.notify_push,
      notify_email: form.notify_email,
      email_to: form.email_to.trim(),
    }
    setSaving(true)
    try {
      if (editing) {
        await api.put(`/automations/${editing.id}`, payload)
        setNotice(t('automations.updated'))
      } else {
        await api.post('/automations', payload)
        setNotice(t('automations.created'))
      }
      setFormOpen(false)
      await refetch()
    } catch (e) {
      setFormError(e.message || t('automations.saveError'))
    } finally {
      setSaving(false)
    }
  }

  async function toggleEnabled(auto) {
    setActionError('')
    setNotice('')
    setBusyId(auto.id)
    try {
      await api.put(`/automations/${auto.id}`, {
        name: auto.name,
        prompt: auto.prompt,
        schedule: auto.schedule,
        timezone: auto.timezone,
        scope_node_id: auto.scope_node_id || '',
        model: auto.model || 'auto',
        enabled: !auto.enabled,
        notify_push: Boolean(auto.notify_push),
        notify_email: Boolean(auto.notify_email),
        email_to: auto.email_to || '',
      })
      await refetch()
    } catch (e) {
      setActionError(e.message || t('automations.actionError'))
    } finally {
      setBusyId('')
    }
  }

  async function runNow(auto) {
    setActionError('')
    setNotice('')
    setBusyId(auto.id)
    try {
      await api.post(`/automations/${auto.id}/run`, {})
      setNotice(t('automations.runQueued'))
      await refetch()
    } catch (e) {
      setActionError(e.message || t('automations.actionError'))
    } finally {
      setBusyId('')
    }
  }

  async function removeAutomation(auto) {
    if (!window.confirm(t('automations.deleteConfirm', { name: auto.name }))) return
    setActionError('')
    setBusyId(auto.id)
    try {
      await api.del(`/automations/${auto.id}`)
      setNotice(t('automations.deleted'))
      await refetch()
    } catch (e) {
      setActionError(e.message || t('automations.actionError'))
    } finally {
      setBusyId('')
    }
  }

  async function openReports(auto) {
    setActionError('')
    setReports({ automation: auto, loading: true, runs: [] })
    try {
      const runs = await api.get(`/automations/${auto.id}/runs?limit=20`)
      setReports({ automation: auto, loading: false, runs: Array.isArray(runs) ? runs : [] })
    } catch (e) {
      setReports({ automation: auto, loading: false, runs: [], error: e.message || t('automations.actionError') })
    }
  }

  const latestRun = reports?.runs?.[0] || null

  return (
    <div className="mx-auto max-w-[1120px] space-y-6 pb-12">
      <header className="flex flex-col gap-3 border-b border-outline-variant/70 pb-5 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-[.16em] text-primary">{t('automations.eyebrow')}</p>
          <h1 className="text-2xl font-extrabold tracking-tight text-on-surface md:text-3xl">{t('automations.title')}</h1>
          <p className="mt-1 max-w-2xl text-sm text-on-surface-variant">{t('automations.subtitle')}</p>
        </div>
        <button
          type="button"
          onClick={openCreate}
          className="inline-flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl bg-primary px-4 text-xs font-semibold text-on-primary hover:bg-primary/90"
        >
          <span className="material-symbols-outlined text-[18px]" aria-hidden="true">add</span>
          {t('automations.new')}
        </button>
      </header>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-error/40 bg-error-container/40 px-4 py-3 text-sm text-on-error-container">
          <span>{t('automations.loadError')}</span>
          <button type="button" onClick={refetch} className="font-semibold underline underline-offset-2">{t('common.retry')}</button>
        </div>
      )}
      <Toast
        key={actionError || notice}
        message={actionError || notice}
        tone={actionError ? 'error' : 'success'}
        onClose={() => { setActionError(''); setNotice('') }}
      />

      {loading && !automations ? (
        <div className="space-y-3" role="status" aria-label={t('common.loading')}>
          {[0, 1].map((item) => <div key={item} className="h-28 animate-pulse rounded-2xl bg-surface-container-low" />)}
        </div>
      ) : list.length === 0 ? (
        <section className="border-y border-outline-variant/80 px-6 py-14 text-center">
          <span className="material-symbols-outlined text-[34px] text-primary" aria-hidden="true">schedule</span>
          <h2 className="mt-3 text-lg font-bold text-on-surface">{t('automations.emptyTitle')}</h2>
          <p className="mx-auto mt-1 max-w-md text-sm text-on-surface-variant">{t('automations.emptyText')}</p>
          <button type="button" onClick={openCreate} className="mt-5 inline-flex min-h-[44px] items-center rounded-xl bg-primary px-4 text-sm font-semibold text-on-primary">
            {t('automations.new')}
          </button>
        </section>
      ) : (
        <div className="space-y-3">
          {list.map((auto) => {
            const status = auto.last_status || 'idle'
            const busy = busyId === auto.id
            const parsed = parseSchedule(auto.schedule)
            return (
              <article key={auto.id} className="rounded-2xl border border-outline-variant/75 bg-surface-container-lowest/60 p-4 md:p-5 space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="text-base font-bold text-on-surface">{sanitizeSensitiveText(auto.name)}</h2>
                      <Badge variant={auto.enabled ? 'ok' : 'offline'}>{auto.enabled ? t('automations.enabled') : t('automations.paused')}</Badge>
                      <Badge variant={statusVariant(status)}>{t(`automations.status_${status}`) || status}</Badge>
                    </div>
                    <p className="max-w-3xl text-xs leading-5 text-on-surface-variant line-clamp-2">{sanitizeSensitiveText(auto.prompt)}</p>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <button type="button" onClick={() => openReports(auto)} className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-outline-variant/75 px-3 text-xs font-semibold text-on-surface hover:bg-surface-container">
                      <span className="material-symbols-outlined text-[16px]" aria-hidden="true">description</span>
                      {t('automations.viewReport')}
                    </button>
                    <button type="button" disabled={busy || status === 'running'} onClick={() => runNow(auto)} className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-primary/45 px-3 text-xs font-semibold text-primary hover:bg-primary/10 disabled:opacity-50">
                      <span className={`material-symbols-outlined text-[16px] ${status === 'running' ? 'animate-spin' : ''}`} aria-hidden="true">{status === 'running' ? 'progress_activity' : 'play_arrow'}</span>
                      {t('automations.runNow')}
                    </button>
                    <button type="button" disabled={busy} onClick={() => toggleEnabled(auto)} className="inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-outline-variant/75 px-3 text-xs font-semibold text-on-surface hover:bg-surface-container disabled:opacity-50">
                      <span className="material-symbols-outlined text-[16px]" aria-hidden="true">{auto.enabled ? 'pause' : 'play_arrow'}</span>
                      {auto.enabled ? t('automations.pause') : t('automations.activate')}
                    </button>
                    <button type="button" onClick={() => openEdit(auto)} className="grid min-h-9 min-w-9 place-items-center rounded-lg border border-outline-variant/75 text-on-surface-variant hover:bg-surface-container hover:text-on-surface" aria-label={t('automations.edit')} title={t('automations.edit')}>
                      <span className="material-symbols-outlined text-[17px]" aria-hidden="true">edit</span>
                    </button>
                    <button type="button" disabled={busy} onClick={() => removeAutomation(auto)} className="grid min-h-9 min-w-9 place-items-center rounded-lg border border-outline-variant/75 text-on-surface-variant hover:bg-error-container/40 hover:text-error disabled:opacity-50" aria-label={t('automations.delete')} title={t('automations.delete')}>
                      <span className="material-symbols-outlined text-[17px]" aria-hidden="true">delete</span>
                    </button>
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-2 border-t border-outline-variant/55 pt-3 text-xs text-on-surface-variant sm:grid-cols-2 lg:grid-cols-4">
                  <div>
                    <div className="text-[10px] font-semibold uppercase tracking-wider">{t('automations.schedule')}</div>
                    <div className="mt-0.5 font-mono text-on-surface">{auto.schedule}</div>
                    <div className="text-[10px]">{auto.timezone} · {formatScheduleLabel({ ...parsed, schedule: auto.schedule, customSchedule: parsed.customSchedule || auto.schedule }, t)}</div>
                  </div>
                  <div>
                    <div className="text-[10px] font-semibold uppercase tracking-wider">{t('automations.nextRun')}</div>
                    <div className="mt-0.5 text-on-surface">{auto.next_run_at ? formatRelativeTime(auto.next_run_at) : '--'}</div>
                  </div>
                  <div>
                    <div className="text-[10px] font-semibold uppercase tracking-wider">{t('automations.lastRun')}</div>
                    <div className="mt-0.5 text-on-surface">{auto.last_run_at ? formatRelativeTime(auto.last_run_at) : t('automations.never')}</div>
                    {auto.last_error && <div className="text-[10px] text-error truncate" title={auto.last_error}>{sanitizeSensitiveText(auto.last_error)}</div>}
                  </div>
                  <div>
                    <div className="text-[10px] font-semibold uppercase tracking-wider">{t('automations.notifications')}</div>
                    <div className="mt-0.5 flex flex-wrap gap-1.5">
                      {auto.notify_push && <span className="rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-semibold text-primary">{t('automations.push')}</span>}
                      {auto.notify_email && <span className="rounded-full bg-tertiary-container/30 px-2 py-0.5 text-[10px] font-semibold text-tertiary">{t('automations.email')}</span>}
                      {!auto.notify_push && !auto.notify_email && <span className="text-[11px]">{t('automations.inAppOnly')}</span>}
                    </div>
                    <div className="mt-1 text-[10px]">{auto.scope_node_id ? `${t('automations.scope')}: ${auto.scope_node_id}` : t('automations.allNodes')}</div>
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}

      <Modal open={formOpen} onClose={() => { if (!saving) setFormOpen(false) }} title={editing ? t('automations.editTitle') : t('automations.formTitle')}>
        <form onSubmit={saveAutomation} className="space-y-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <label className="space-y-1 md:col-span-2">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.name')}</span>
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} maxLength={120} required className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface" placeholder={t('automations.namePlaceholder')} />
            </label>
            <label className="space-y-1 md:col-span-2">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.prompt')}</span>
              <textarea value={form.prompt} onChange={(e) => setForm({ ...form, prompt: e.target.value })} maxLength={4000} rows={4} required className="w-full resize-y rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface" placeholder={t('automations.promptPlaceholder')} />
            </label>
            <label className="space-y-1">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.frequency')}</span>
              <select value={form.frequency} onChange={(e) => setForm({ ...form, frequency: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface">
                <option value="daily">{t('automations.daily')}</option>
                <option value="weekly">{t('automations.weekly')}</option>
                <option value="hourly">{t('automations.hourly')}</option>
                <option value="custom">{t('automations.custom')}</option>
              </select>
            </label>
            {form.frequency !== 'custom' && (
              <label className="space-y-1">
                <span className="text-xs font-semibold text-on-surface-variant">{t('automations.time')}</span>
                <input type="time" value={form.time} onChange={(e) => setForm({ ...form, time: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface" />
              </label>
            )}
            {form.frequency === 'weekly' && (
              <label className="space-y-1">
                <span className="text-xs font-semibold text-on-surface-variant">{t('automations.weekday')}</span>
                <select value={form.weekday} onChange={(e) => setForm({ ...form, weekday: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface">
                  {WEEKDAYS.map((day) => <option key={day.value} value={day.value}>{t(`automations.${day.key}`)}</option>)}
                </select>
              </label>
            )}
            {form.frequency === 'custom' && (
              <label className="space-y-1 md:col-span-2">
                <span className="text-xs font-semibold text-on-surface-variant">{t('automations.cron')}</span>
                <input value={form.customSchedule} onChange={(e) => setForm({ ...form, customSchedule: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 font-mono text-sm text-on-surface" placeholder="30 12 * * *" />
                <span className="block text-[10px] text-on-surface-variant">{t('automations.cronHint')}</span>
              </label>
            )}
            <label className="space-y-1">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.timezone')}</span>
              <input value={form.timezone} onChange={(e) => setForm({ ...form, timezone: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 font-mono text-sm text-on-surface" placeholder="America/Lima" />
            </label>
            <label className="space-y-1">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.scope')}</span>
              <select value={form.scope_node_id} onChange={(e) => setForm({ ...form, scope_node_id: e.target.value })} className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface">
                <option value="">{t('automations.allNodes')}</option>
                {nodeOptions.map((node) => <option key={node.node_id} value={node.node_id}>{node.name || node.node_id} ({node.node_id})</option>)}
              </select>
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-4 rounded-xl border border-outline-variant/70 px-3 py-2.5 text-xs text-on-surface">
            <label className="inline-flex items-center gap-2">
              <input type="checkbox" checked={form.enabled} onChange={(e) => setForm({ ...form, enabled: e.target.checked })} />
              {t('automations.enabled')}
            </label>
            <label className="inline-flex items-center gap-2">
              <input type="checkbox" checked={form.notify_push} onChange={(e) => setForm({ ...form, notify_push: e.target.checked })} />
              {t('automations.push')}
            </label>
            <label className="inline-flex items-center gap-2">
              <input type="checkbox" checked={form.notify_email} onChange={(e) => setForm({ ...form, notify_email: e.target.checked })} />
              {t('automations.email')}
            </label>
          </div>

          {form.notify_email && (
            <label className="block space-y-1">
              <span className="text-xs font-semibold text-on-surface-variant">{t('automations.emailTo')}</span>
              <input type="email" value={form.email_to} onChange={(e) => setForm({ ...form, email_to: e.target.value })} required className="w-full rounded-lg border border-outline-variant bg-background px-3 py-2.5 text-sm text-on-surface" placeholder="sistemas@geofal.com.pe" />
            </label>
          )}

          {formError && <p role="alert" className="text-xs font-medium text-error">{formError}</p>}
          <div className="flex justify-end gap-2 pt-1">
            <button type="button" disabled={saving} onClick={() => setFormOpen(false)} className="min-h-[42px] rounded-xl border border-outline-variant px-4 text-xs font-semibold text-on-surface-variant">{t('common.cancel')}</button>
            <button type="submit" disabled={saving} className="min-h-[42px] rounded-xl bg-primary px-4 text-xs font-semibold text-on-primary disabled:opacity-50">{saving ? t('common.saving') : t('common.save')}</button>
          </div>
        </form>
      </Modal>

      <Modal open={Boolean(reports)} onClose={() => setReports(null)} size="2xl" title={reports?.automation ? `${t('automations.reportTitle')}: ${reports.automation.name}` : t('automations.reportTitle')}>
        {reports && (
          <div className="space-y-4">
            {reports.loading ? (
              <p className="text-sm text-on-surface-variant">{t('common.loading')}</p>
            ) : reports.error ? (
              <p role="alert" className="text-sm text-error">{reports.error}</p>
            ) : reports.runs.length === 0 ? (
              <p className="text-sm text-on-surface-variant">{t('automations.historyEmpty')}</p>
            ) : (
              <>
                {latestRun && (
                  <div className="space-y-2">
                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-on-surface-variant">
                      <Badge variant={statusVariant(latestRun.status)}>{t(`automations.status_${latestRun.status}`) || latestRun.status}</Badge>
                      <span>{formatDateTime(latestRun.started_at)}</span>
                      <span>· {t('automations.findings')}: {latestRun.findings} ({t('automations.criticalFindings')}: {latestRun.critical_findings})</span>
                    </div>
                    {latestRun.error && <p className="text-xs text-error">{sanitizeSensitiveText(latestRun.error)}</p>}
                    {latestRun.report && (
                      <div className="max-h-[56vh] overflow-y-auto rounded-xl border border-outline-variant/70 bg-surface-container-low/45 p-4 md:p-5">
                        <FormattedMessage text={latestRun.report} />
                      </div>
                    )}
                  </div>
                )}
                <div className="border-t border-outline-variant/60 pt-3">
                  <div className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-on-surface-variant">{t('automations.runsHistory')}</div>
                  <div className="max-h-52 space-y-1.5 overflow-auto pr-1">
                    {reports.runs.map((run) => (
                      <button
                        key={run.id}
                        type="button"
                        onClick={() => setReports({ ...reports, runs: [run, ...reports.runs.filter((item) => item.id !== run.id)] })}
                        className="flex w-full items-center justify-between gap-2 rounded-lg border border-outline-variant/55 px-2.5 py-2 text-left text-[11px] text-on-surface hover:bg-surface-container"
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <span className="material-symbols-outlined text-[15px] text-primary" aria-hidden="true">{run.trigger === 'manual' ? 'touch_app' : 'schedule'}</span>
                          <span className="truncate">{formatDateTime(run.started_at)}</span>
                        </span>
                        <Badge variant={statusVariant(run.status)}>{t(`automations.status_${run.status}`) || run.status}</Badge>
                      </button>
                    ))}
                  </div>
                </div>
              </>
            )}
          </div>
        )}
      </Modal>
    </div>
  )
}
