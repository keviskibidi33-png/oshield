import { useState, useCallback, useMemo } from 'react'
import { useNavigate } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { Badge, incidentStatusVariant } from '../shared/Badge'
import { sanitizeSensitiveText } from '../../lib/sanitize'

const CLOSED_STATUSES = new Set(['resolved', 'rejected', 'annulled'])
const DIMMED_STATUSES = new Set(['annulled', 'rejected', 'cancelled'])

export function LogsView() {
  const navigate = useNavigate()
  const { t, formatRelativeTime } = useI18n()
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('critical')

  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: incidents, loading, error, refetch } = usePolling(fetchIncidents, 5000)

  const list = incidents || []
  const incidentsReady = Array.isArray(incidents)
  const criticalCount = list.filter((i) => !CLOSED_STATUSES.has(i.status)).length
  const resolvedCount = list.filter((i) => i.status === 'resolved').length

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return list.filter((inc) => {
      if (filter === 'critical' && CLOSED_STATUSES.has(inc.status)) return false
      if (filter === 'resolved' && inc.status !== 'resolved') return false
      if (!q) return true
      return (
        (inc.log_line || '').toLowerCase().includes(q) ||
        (inc.node_id || '').toLowerCase().includes(q) ||
        (inc.service || '').toLowerCase().includes(q)
      )
    })
  }, [list, filter, search])

  function exportCSV() {
    const header = 'id,node_id,service,status,timestamp,log_line\n'
    const rows = filtered.map((i) =>
      [i.id, i.node_id, i.service, i.status, i.timestamp, `"${sanitizeSensitiveText(i.log_line).replace(/"/g, '""')}"`].join(',')
    ).join('\n')
    const blob = new Blob([header + rows], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `ozyshield-incidents-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="space-y-5 pb-12">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('logs.title')}</h1>
          <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('logs.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={exportCSV}
            className="min-h-[42px] px-4 py-2 rounded-xl border border-outline-variant bg-surface-container-lowest text-xs font-semibold text-on-surface flex items-center justify-center gap-1.5 hover:bg-surface-container"
          >
          <span className="material-symbols-outlined text-[18px]">download</span>
          {t('logs.exportCsv')}
          </button>
        </div>
      </div>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-error/40 bg-error-container/40 px-4 py-3 text-sm text-on-error-container">
          <span>{t('common.connectionError')}</span>
          <button type="button" onClick={refetch} className="font-semibold underline underline-offset-2">{t('common.retry')}</button>
        </div>
      )}

      {/* Real KPI Summary */}
      <div className="logs-metrics grid grid-cols-3 border-y border-outline-variant/80 bg-surface-container-low/35">
        <div className="dashboard-metric p-3 md:p-4 flex items-center justify-between gap-2">
          <div>
            <div className="text-[11px] uppercase text-on-surface-variant font-semibold">{t('logs.totalInFeed')}</div>
            <div className="text-xl md:text-2xl font-bold text-on-surface mt-1">{incidentsReady ? list.length : '—'}</div>
          </div>
          <span className="material-symbols-outlined text-primary text-[24px]">list_alt</span>
        </div>
        <div className="dashboard-metric p-3 md:p-4 flex items-center justify-between gap-2">
          <div>
            <div className="text-[11px] uppercase text-on-surface-variant font-semibold">{t('logs.criticalActive')}</div>
            <div className={`text-xl md:text-2xl font-bold mt-1 ${criticalCount > 0 ? 'text-error' : 'text-success'}`}>{incidentsReady ? criticalCount : '—'}</div>
          </div>
          <span className={`material-symbols-outlined text-[24px] ${criticalCount > 0 ? 'text-error' : 'text-success'}`}>
            {criticalCount > 0 ? 'warning' : 'verified_user'}
          </span>
        </div>
        <div className="dashboard-metric p-3 md:p-4 flex items-center justify-between gap-2">
          <div>
            <div className="text-[11px] uppercase text-on-surface-variant font-semibold">{t('logs.resolvedCount')}</div>
            <div className="text-xl md:text-2xl font-bold text-primary mt-1">{incidentsReady ? resolvedCount : '—'}</div>
          </div>
          <span className="material-symbols-outlined text-primary text-[24px]">task_alt</span>
        </div>
      </div>

      {/* Search & Filter */}
      <div className="flex flex-col sm:flex-row gap-3">
        <div className="relative flex-1">
          <span className="material-symbols-outlined text-on-surface-variant text-[18px] absolute left-3 top-1/2 -translate-y-1/2">search</span>
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            aria-label={t('logs.searchPlaceholder')}
            placeholder={t('logs.searchPlaceholder')}
            className="w-full pl-10 pr-4 py-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant text-sm text-on-surface outline-none focus:border-primary"
          />
        </div>
        <div className="flex gap-1.5">
          {[
            { id: 'all', label: t('logs.filterAll') },
            { id: 'critical', label: t('logs.filterCritical') },
            { id: 'resolved', label: t('logs.filterResolved') },
          ].map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setFilter(f.id)}
              className={`min-h-[42px] px-3.5 py-2 rounded-xl text-xs font-semibold border transition-colors ${
                filter === f.id
                  ? 'bg-primary text-on-primary border-primary'
                  : 'bg-surface-container-lowest text-on-surface-variant border-outline-variant'
              }`}
            >
              {f.label}
            </button>
          ))}
        </div>
      </div>

      {loading && !incidents ? (
        <div className="space-y-3" aria-label={t('common.loading')}>
          {[0, 1, 2].map((item) => <div key={item} className="h-20 animate-pulse rounded-xl border border-outline-variant bg-surface-container-low" />)}
        </div>
      ) : !incidentsReady ? (
        <div className="tonal-card p-8 rounded-2xl text-center text-xs text-on-surface-variant">{t('common.connectionError')}</div>
      ) : filtered.length === 0 ? (
        <div className="tonal-card p-8 rounded-2xl text-center text-xs text-on-surface-variant">{t('logs.noIncidents')}</div>
      ) : (
        <div className="overflow-hidden border-y border-outline-variant/80">
          <div className="md:hidden divide-y divide-outline-variant/80">
            {filtered.map((inc) => (
              <button
                key={inc.id}
                type="button"
                onClick={() => navigate(`/incidents/${inc.id}`)}
                className={`data-row w-full text-left p-4 space-y-1.5 hover:bg-surface-container-low transition-opacity ${DIMMED_STATUSES.has(inc.status) ? 'opacity-55 hover:opacity-80' : ''}`}
              >
                <div className="flex items-center justify-between gap-2">
                  <Badge variant={incidentStatusVariant(inc.status)}>{inc.status}</Badge>
                  <span className="text-[11px] text-on-surface-variant">
                    {formatRelativeTime(inc.timestamp)}
                    {inc.occurrences > 1 ? <span className="ml-1 font-mono text-primary">x{inc.occurrences}</span> : null}
                  </span>
                </div>
                <div className="text-xs font-mono text-on-surface line-clamp-2">{sanitizeSensitiveText(inc.log_line)}</div>
                <div className="text-[11px] text-on-surface-variant">{inc.node_id} · {inc.service}</div>
              </button>
            ))}
          </div>

          <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-left border-collapse">
              <thead>
                <tr className="border-b border-outline-variant text-[11px] uppercase tracking-wider text-on-surface-variant">
                  <th className="py-3 px-5">{t('dashboard.status')}</th>
                  <th className="py-3 px-4">{t('dashboard.nodeId')}</th>
                  <th className="py-3 px-4">{t('incident.involvedService')}</th>
                  <th className="py-3 px-4">{t('incident.rawLogTitle')}</th>
                  <th className="py-3 px-5 text-right">{t('incident.detectionTime')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant text-sm">
                {filtered.map((inc) => (
                  <tr
                    key={inc.id}
                    tabIndex={0}
                    aria-label={inc.id}
                    onClick={() => navigate(`/incidents/${inc.id}`)}
                    onKeyDown={(event) => { if (event.key === 'Enter') navigate(`/incidents/${inc.id}`) }}
                    className={`data-row hover:bg-surface-container-low cursor-pointer transition-all focus-visible:bg-surface-container-low ${DIMMED_STATUSES.has(inc.status) ? 'opacity-55 hover:opacity-80' : ''}`}
                  >
                    <td className="py-3.5 px-5"><Badge variant={incidentStatusVariant(inc.status)}>{inc.status}</Badge></td>
                    <td className="py-3.5 px-4 font-mono text-xs text-on-surface">{inc.node_id}</td>
                    <td className="py-3.5 px-4 text-xs text-on-surface-variant">{inc.service}</td>
                    <td className="py-3.5 px-4 font-mono text-xs text-on-surface max-w-md truncate">
                      <div className="truncate">{sanitizeSensitiveText(inc.log_line)}</div>
                      {inc.occurrences > 1 && <div className="mt-0.5 text-[10px] font-sans text-primary">{t('incident.groupedOccurrences', { count: inc.occurrences })}</div>}
                    </td>
                    <td className="py-3.5 px-5 text-right text-xs text-on-surface-variant">{formatRelativeTime(inc.timestamp)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
