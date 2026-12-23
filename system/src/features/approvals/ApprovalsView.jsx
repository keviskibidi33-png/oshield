import { useCallback, useMemo } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../../lib/api'
import { usePolling } from '../../hooks/useApi'
import { useI18n } from '../../contexts/I18nContext'
import { ApprovalSheet } from './ApprovalSheet'
import { Badge, incidentStatusVariant } from '../../components/shared/Badge'

const CLOSED = new Set(['resolved', 'rejected', 'annulled', 'cancelled'])

export function ApprovalsView() {
  const { t, formatRelativeTime } = useI18n()
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data, loading, error, refetch } = usePolling(fetchIncidents, 5000)
  const proposals = useMemo(
    () => (Array.isArray(data) ? data : []).filter((item) => item.proposed_action && !item.manual_only && !CLOSED.has(item.status)),
    [data]
  )

  return (
    <div className="mx-auto max-w-[1120px] space-y-6 pb-12">
      <header className="flex flex-col gap-3 border-b border-outline-variant/70 pb-5 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-[.16em] text-primary">{t('approvals.eyebrow')}</p>
          <h1 className="text-2xl font-extrabold tracking-tight text-on-surface md:text-3xl">{t('approvals.title')}</h1>
          <p className="mt-1 max-w-2xl text-sm text-on-surface-variant">{t('approvals.subtitle')}</p>
        </div>
        <div className="flex items-center gap-3">
          {data && (
            <span role="status" aria-live="polite" className="font-mono text-xs text-on-surface-variant">
              {proposals.length} {t('approvals.pending')}
            </span>
          )}
        </div>
      </header>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-error/40 bg-error-container/40 px-4 py-3 text-sm text-on-error-container">
          <span>{t('common.connectionError')}</span>
          <button type="button" onClick={refetch} className="font-semibold underline underline-offset-2">{t('common.retry')}</button>
        </div>
      )}

      {loading && !data ? (
        <div className="space-y-5 border-y border-outline-variant/80 py-5" role="status" aria-label={t('common.loading')}>
          {[0, 1].map((item) => (
            <div key={item} className="space-y-4 border-b border-outline-variant/65 pb-5 last:border-0">
              <div className="h-4 w-36 animate-pulse rounded bg-surface-container-high" />
              <div className="h-3 w-64 max-w-full animate-pulse rounded bg-surface-container-low" />
              <div className="h-16 animate-pulse bg-surface-container-low/70" />
            </div>
          ))}
        </div>
      ) : proposals.length === 0 ? (
        <section className="border-y border-outline-variant/80 px-6 py-14 text-center">
          <span className="material-symbols-outlined text-[32px] text-success" aria-hidden="true">verified_user</span>
          <h2 className="mt-3 text-lg font-bold text-on-surface">{t('approvals.emptyTitle')}</h2>
          <p className="mx-auto mt-1 max-w-md text-sm text-on-surface-variant">{t('approvals.emptyText')}</p>
          <Link to="/logs" className="mt-5 inline-flex min-h-[44px] items-center rounded-xl bg-primary px-4 text-sm font-semibold text-on-primary">{t('approvals.viewIncidents')}</Link>
        </section>
      ) : (
        <div className="space-y-4">
          {proposals.map((incident) => (
          <article key={incident.id} className="approval-record overflow-hidden border-b border-outline-variant/80">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-outline-variant/70 px-2 py-4 md:px-3">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="material-symbols-outlined shrink-0 text-[19px] text-primary" aria-hidden="true">approval</span>
                  <div className="min-w-0">
                    <Link to={`/incidents/${incident.id}`} className="block truncate font-mono text-sm font-semibold text-on-surface hover:text-primary">{incident.id}</Link>
                    <p className="mt-0.5 truncate text-xs text-on-surface-variant">{incident.node_id} / {incident.service} · {formatRelativeTime(incident.timestamp)}</p>
                  </div>
                </div>
                <Badge variant={incidentStatusVariant(incident.status)}>{incident.status}</Badge>
              </div>
              <div className="px-2 py-4 md:px-3 md:py-5">
                <ApprovalSheet incident={incident} onCompleted={() => refetch()} />
              </div>
            </article>
          ))}
        </div>
      )}
      {data && data.length > proposals.length && (
        <p className="text-center text-xs text-on-surface-variant">{t('approvals.filteredNote')}</p>
      )}
    </div>
  )
}
