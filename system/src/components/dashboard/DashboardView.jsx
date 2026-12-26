import { useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { Badge, incidentStatusVariant } from '../shared/Badge'
import { sanitizeSensitiveText } from '../../lib/sanitize'

const CLOSED_INCIDENT_STATUSES = new Set(['resolved', 'rejected', 'annulled', 'cancelled'])

function isNodeOnline(lastSeen) {
  return Date.now() - new Date(lastSeen).getTime() < 90_000
}

function nodeDeviceIcon(node) {
  const id = String(node?.node_id || '').toLowerCase()
  const name = String(node?.name || '').toLowerCase()
  if (node?.telemetry?.pve || id === 'pve' || name.includes('proxmox')) return 'dns'
  if (node?.telemetry?.docker || id.includes('vm') || name.includes('ubuntu')) return 'computer'
  return 'developer_board'
}

function KpiCard({ icon, iconColor, label, value, subtext, valueColor = 'text-on-surface', onClick }) {
  const className = `group dashboard-metric px-3 py-3 md:px-5 md:py-4 flex flex-col justify-between gap-3 text-left w-full ${onClick ? 'cursor-pointer transition-colors duration-150 hover:bg-surface-container-high/80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary/45' : ''}`
  const content = (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] md:text-xs font-semibold uppercase tracking-wider text-on-surface-variant">
          {label}
        </span>
        <span className={`material-symbols-outlined flex-shrink-0 text-[20px] ${iconColor}`} aria-hidden="true">{icon}</span>
      </div>
      <div>
        <div className={`text-2xl md:text-3xl font-bold tracking-tight ${valueColor}`}>{value}</div>
        <div className="text-xs text-on-surface-variant mt-1">{subtext}</div>
      </div>
    </>
  )
  if (onClick) {
    return (
      <button type="button" onClick={onClick} className={className}>
        {content}
      </button>
    )
  }
  return <div className={className}>{content}</div>
}

export function DashboardView() {
  const navigate = useNavigate()
  const { t, formatRelativeTime } = useI18n()

  const fetchNodes = useCallback(() => api.get('/nodes'), [])
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: nodes, loading: loadingNodes, error: errorNodes, refetch: refetchNodes } = usePolling(fetchNodes, 5000)
  const { data: incidents, loading: loadingInc, error: errorInc, refetch: refetchInc } = usePolling(fetchIncidents, 5000)

  const nodeList = nodes || []
  const incList = incidents || []
  const nodesReady = Array.isArray(nodes)
  const incidentsReady = Array.isArray(incidents)
  const onlineCount = nodeList.filter((n) => isNodeOnline(n.last_seen)).length
  const activeIncidents = incList.filter((i) => !CLOSED_INCIDENT_STATUSES.has(i.status))
  const activeCount = activeIncidents.length
  const resolvedCount = incList.filter((i) => i.status === 'resolved').length
  const healthPct = nodeList.length > 0 ? Math.round((onlineCount / nodeList.length) * 100) : null

  if (loadingNodes && loadingInc && !nodes && !incidents) {
    return (
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 md:gap-4 animate-pulse">
        {[...Array(4)].map((_, i) => (
          <div key={i} className="tonal-card p-5 rounded-2xl h-32" />
        ))}
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('dashboard.title')}</h1>
        <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('dashboard.subtitle')}</p>
      </div>

      {(errorNodes || errorInc) && (
        <div className="p-4 rounded-xl bg-error-container/30 border border-error/40 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 text-xs text-error">
            <span className="material-symbols-outlined text-[18px]">cloud_off</span>
            <span>{t('common.connectionError')}{errorNodes && errorInc ? '' : ` · ${errorNodes ? t('nodes.title') : t('logs.title')}`}</span>
          </div>
          <button type="button" onClick={() => { refetchNodes(); refetchInc() }} className="text-xs font-semibold text-primary hover:underline">
            {t('common.retry')}
          </button>
        </div>
      )}

      {/* KPI Row */}
      <section className="grid grid-cols-2 lg:grid-cols-4 border-y border-outline-variant/80 bg-surface-container-low/35">
        <KpiCard
          icon="dns"
          iconColor="text-primary"
          label={t('dashboard.totalNodes')}
          value={nodesReady ? nodeList.length : '-'}
          subtext={nodesReady ? t('dashboard.nodesOnlineOf', { online: onlineCount, total: nodeList.length }) : t('common.unknown')}
          onClick={() => navigate('/nodes')}
        />
        <KpiCard
          icon={activeCount > 0 ? 'warning' : 'verified_user'}
          iconColor={activeCount > 0 ? 'text-error' : 'text-success'}
          label={t('dashboard.activeIncidents')}
          value={incidentsReady ? String(activeCount).padStart(2, '0') : '-'}
          valueColor={activeCount > 0 ? 'text-error' : 'text-success'}
          subtext={!incidentsReady ? t('common.unknown') : activeCount > 0 ? t('dashboard.highPriorityCount', { count: activeCount }) : t('dashboard.allClear')}
          onClick={() => navigate('/logs')}
        />
        <KpiCard
          icon="task_alt"
          iconColor="text-primary"
          label={t('dashboard.resolved')}
          value={incidentsReady ? resolvedCount : '-'}
          subtext={incidentsReady ? t('dashboard.resolvedRatio', { resolved: resolvedCount, total: incList.length }) : t('common.unknown')}
          onClick={() => navigate('/logs')}
        />
        <KpiCard
          icon="monitor_heart"
          iconColor={healthPct === null ? 'text-on-surface-variant' : healthPct >= 80 ? 'text-success' : 'text-tertiary'}
          label={t('dashboard.systemHealth')}
          value={healthPct === null ? '-' : `${healthPct}%`}
          valueColor={healthPct === null ? 'text-on-surface-variant' : healthPct >= 80 ? 'text-success' : 'text-tertiary'}
          subtext={nodesReady ? t('dashboard.healthyNodes', { online: onlineCount }) : t('common.unknown')}
          onClick={() => navigate('/nodes')}
        />
      </section>

      {/* Main Content */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        {/* Live Fleet */}
        <section className="lg:col-span-8 overflow-hidden border-y border-outline-variant/80">
          <div className="px-1 py-4 border-b border-outline-variant/80 flex items-center justify-between">
            <div className="flex items-center gap-2.5">
              <span className="material-symbols-outlined text-primary text-[20px]">hub</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('dashboard.fleetTitle')}</h2>
            </div>
            <span className="inline-flex items-center gap-1.5 text-[11px] font-bold text-success">
              <span className="w-1.5 h-1.5 rounded-full bg-success" />
              {t('dashboard.live')}
            </span>
          </div>

          {nodeList.length === 0 ? (
            <div className="p-8 text-center text-xs text-on-surface-variant">{t('nodes.noNodes')}</div>
          ) : (
            <>
              {/* Mobile Touch Cards */}
              <div className="md:hidden divide-y divide-outline-variant">
                {nodeList.map((n) => {
                  const online = isNodeOnline(n.last_seen)
                  const svcs = Object.values(n.services || {})
                  const activeSvc = svcs.filter((s) => s === 'active').length
                  return (
                  <button
                      key={n.node_id}
                      type="button"
                      onClick={() => navigate(`/nodes/${n.node_id}`)}
                      className="data-row w-full text-left p-4 flex items-center justify-between gap-3 hover:bg-surface-container-low transition-colors focus-visible:relative"
                    >
                      <div className="flex items-center gap-2.5 min-w-0">
                        <span className={`grid h-9 w-9 shrink-0 place-items-center rounded-xl ${online ? 'bg-primary/10 text-primary' : 'bg-error-container/30 text-error'}`}>
                          <span className="material-symbols-outlined text-[19px]" aria-hidden="true">{nodeDeviceIcon(n)}</span>
                        </span>
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span className={`w-2 h-2 shrink-0 rounded-full ${online ? 'bg-success' : 'bg-error'}`} />
                            <span className="font-mono text-sm font-semibold text-on-surface truncate">{n.name || n.node_id}</span>
                          </div>
                          <div className="text-[10px] text-on-surface-variant mt-0.5 flex items-center gap-1">
                            <span className="material-symbols-outlined text-[12px]" aria-hidden="true">memory</span>
                            {n.cpu_count || 0} vCPU · {n.os} · {activeSvc}/{svcs.length} {t('dashboard.services').toLowerCase()} · {formatRelativeTime(n.last_seen)}
                          </div>
                        </div>
                      </div>
                      <span className="material-symbols-outlined text-on-surface-variant text-[20px]">chevron_right</span>
                    </button>
                  )
                })}
              </div>

              {/* Desktop Table */}
              <div className="hidden md:block overflow-x-auto">
                <table className="w-full text-left border-collapse">
                  <thead>
                    <tr className="border-b border-outline-variant text-[11px] uppercase tracking-wider text-on-surface-variant">
                      <th className="py-3 px-5">{t('dashboard.nodeId')}</th>
                      <th className="py-3 px-4">{t('dashboard.status')}</th>
                      <th className="py-3 px-4">{t('dashboard.services')}</th>
                      <th className="py-3 px-4">{t('dashboard.os')}</th>
                      <th className="py-3 px-5 text-right">{t('dashboard.lastSeen')}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-outline-variant text-sm">
                    {nodeList.map((n) => {
                      const online = isNodeOnline(n.last_seen)
                      const svcs = Object.values(n.services || {})
                      const activeSvc = svcs.filter((s) => s === 'active').length
                      return (
                        <tr
                          key={n.node_id}
                          tabIndex={0}
                          aria-label={n.name || n.node_id}
                          onClick={() => navigate(`/nodes/${n.node_id}`)}
                          onKeyDown={(event) => { if (event.key === 'Enter') navigate(`/nodes/${n.node_id}`) }}
                          className="data-row hover:bg-surface-container-low cursor-pointer transition-colors focus-visible:bg-surface-container-low"
                        >
                          <td className="py-3.5 px-5">
                            <div className="flex items-center gap-2.5">
                              <span className={`grid h-8 w-8 shrink-0 place-items-center rounded-lg ${online ? 'bg-primary/10 text-primary' : 'bg-error-container/30 text-error'}`}>
                                <span className="material-symbols-outlined text-[18px]" aria-hidden="true">{nodeDeviceIcon(n)}</span>
                              </span>
                              <div className="min-w-0">
                                <div className="font-mono font-medium text-on-surface truncate">{n.name || n.node_id}</div>
                                <div className="mt-0.5 flex items-center gap-1 text-[10px] text-on-surface-variant">
                                  <span className="material-symbols-outlined text-[12px]" aria-hidden="true">memory</span>
                                  {n.cpu_count || 0} vCPU · {n.mode || 'dry_run'}
                                </div>
                              </div>
                            </div>
                          </td>
                          <td className="py-3.5 px-4">
                            <Badge variant={online ? 'ok' : 'offline'}>
                              {online ? t('common.online') : t('common.offline')}
                            </Badge>
                          </td>
                          <td className="py-3.5 px-4 text-xs text-on-surface-variant">
                            {activeSvc} / {svcs.length}
                          </td>
                          <td className="py-3.5 px-4 text-xs text-on-surface-variant">{n.os || 'linux'}</td>
                          <td className="py-3.5 px-5 text-right text-xs text-on-surface-variant">{formatRelativeTime(n.last_seen)}</td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            </>
          )}

          <div className="px-1 py-3 border-t border-outline-variant/80 flex justify-end">
            <button
              type="button"
              onClick={() => navigate('/nodes')}
              className="text-xs font-semibold text-primary hover:underline flex items-center gap-1"
            >
              {t('dashboard.viewAllNodes')}
              <span className="material-symbols-outlined text-[16px]">arrow_forward</span>
            </button>
          </div>
        </section>

        {/* Security Pulse */}
        <section className="lg:col-span-4 border-y border-outline-variant/80 py-4 pl-0 lg:pl-5 flex flex-col justify-between gap-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="material-symbols-outlined text-primary text-[20px]">security</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('dashboard.securityPulse')}</h2>
            </div>
            <span className="text-xs text-on-surface-variant">{t('dashboard.eventsCount', { count: activeCount })}</span>
          </div>

          {activeIncidents.length === 0 && incidentsReady ? (
            <div className="py-10 flex flex-col items-center text-center gap-2 text-on-surface-variant">
              <span className="material-symbols-outlined text-success text-[32px]">verified_user</span>
              <p className="text-xs">{t('dashboard.noEvents')}</p>
            </div>
          ) : activeIncidents.length > 0 ? (
            <div className="space-y-3">
              {activeIncidents.slice(0, 5).map((inc) => (
                <button
                  key={inc.id}
                  type="button"
                  onClick={() => navigate(`/incidents/${inc.id}`)}
                  className="data-row w-full text-left p-3 border-t border-outline-variant/65 hover:bg-surface-container-low transition-colors focus-visible:relative"
                >
                  <div className="flex items-center justify-between gap-2 mb-1">
                    <Badge variant={incidentStatusVariant(inc.status)}>{inc.status}</Badge>
                    <span className="text-[11px] text-on-surface-variant">
                      {formatRelativeTime(inc.timestamp)}
                      {inc.occurrences > 1 ? <span className="ml-1 font-mono text-primary">x{inc.occurrences}</span> : null}
                    </span>
                  </div>
                  <div className="text-xs font-mono text-on-surface truncate">{inc.node_id} · {inc.service}</div>
                  <div className="text-[11px] text-on-surface-variant truncate mt-0.5">{sanitizeSensitiveText(inc.log_line)}</div>
                </button>
              ))}
            </div>
          ) : (
            <div className="py-10 text-center text-xs text-on-surface-variant">{loadingInc ? t('common.loading') : t('common.unknown')}</div>
          )}

          <button
            type="button"
            onClick={() => navigate('/logs')}
            className="w-full min-h-[42px] py-2 rounded-xl border border-outline-variant text-xs font-semibold text-on-surface hover:bg-surface-container transition-colors"
          >
            {t('logs.title')}
          </button>
        </section>
      </div>
      <figure className="overflow-hidden rounded-xl border border-outline-variant/55">
        <img
          src="/images/ozyshield-peruvian-andes-dawn.jpg"
          alt={t('login.footerLandscapeAlt')}
          className="h-20 w-full object-cover object-[center_35%] sm:h-24"
        />
      </figure>
    </div>
  )
}
