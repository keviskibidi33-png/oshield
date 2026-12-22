import { useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../shared/AIIcon'
import { SimulateIncidentMenu } from '../shared/SimulateIncidentMenu'
import { Badge } from '../shared/Badge'

const CLOSED_INCIDENT_STATUSES = new Set(['resolved', 'rejected', 'annulled'])

function isNodeOnline(lastSeen) {
  return Date.now() - new Date(lastSeen).getTime() < 90_000
}

function KpiCard({ icon, iconBg, iconColor, label, value, subtext, valueColor = 'text-on-surface' }) {
  return (
    <div className="tonal-card p-4 md:p-5 rounded-2xl flex flex-col justify-between gap-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] md:text-xs font-semibold uppercase tracking-wider text-on-surface-variant">
          {label}
        </span>
        <div className={`w-9 h-9 rounded-xl ${iconBg} flex items-center justify-center flex-shrink-0`}>
          <span className={`material-symbols-outlined text-[20px] ${iconColor}`}>{icon}</span>
        </div>
      </div>
      <div>
        <div className={`text-2xl md:text-3xl font-bold tracking-tight ${valueColor}`}>{value}</div>
        <div className="text-xs text-on-surface-variant mt-1">{subtext}</div>
      </div>
    </div>
  )
}

export function DashboardView({ onOpenChat }) {
  const navigate = useNavigate()
  const { t, formatRelativeTime } = useI18n()

  const fetchNodes = useCallback(() => api.get('/nodes'), [])
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: nodes, loading: loadingNodes, error: errorNodes, refetch: refetchNodes } = usePolling(fetchNodes, 5000)
  const { data: incidents, loading: loadingInc, refetch: refetchInc } = usePolling(fetchIncidents, 5000)

  const nodeList = nodes || []
  const incList = incidents || []
  const onlineCount = nodeList.filter((n) => isNodeOnline(n.last_seen)).length
  const activeCount = incList.filter((i) => !CLOSED_INCIDENT_STATUSES.has(i.status)).length
  const resolvedCount = incList.filter((i) => i.status === 'resolved').length
  const healthPct = nodeList.length > 0 ? Math.round((onlineCount / nodeList.length) * 100) : 100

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
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('dashboard.title')}</h1>
          <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('dashboard.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <SimulateIncidentMenu />
          {onOpenChat && (
            <button
              type="button"
              onClick={() => {
                if (window.innerWidth >= 768) onOpenChat()
                else navigate('/assistant')
              }}
              className="min-h-[44px] px-4 py-2 rounded-xl bg-primary text-on-primary text-xs md:text-sm font-semibold flex items-center justify-center gap-2 shadow-sm hover:opacity-90 transition-opacity"
            >
              <AIIcon size={18} />
              {t('dashboard.openAssistant')}
            </button>
          )}
        </div>
      </div>

      {errorNodes && (
        <div className="p-4 rounded-xl bg-error-container/30 border border-error/40 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 text-xs text-error">
            <span className="material-symbols-outlined text-[18px]">cloud_off</span>
            <span>{t('common.connectionError')}</span>
          </div>
          <button type="button" onClick={() => { refetchNodes(); refetchInc() }} className="text-xs font-semibold text-primary hover:underline">
            {t('common.retry')}
          </button>
        </div>
      )}

      {/* KPI Row */}
      <section className="grid grid-cols-2 lg:grid-cols-4 gap-3 md:gap-4">
        <KpiCard
          icon="dns"
          iconBg="bg-primary/15"
          iconColor="text-primary"
          label={t('dashboard.totalNodes')}
          value={nodeList.length}
          subtext={t('dashboard.nodesOnlineOf', { online: onlineCount, total: nodeList.length })}
        />
        <KpiCard
          icon={activeCount > 0 ? 'warning' : 'verified_user'}
          iconBg={activeCount > 0 ? 'bg-error-container/50' : 'bg-success-container/50'}
          iconColor={activeCount > 0 ? 'text-error' : 'text-success'}
          label={t('dashboard.activeIncidents')}
          value={String(activeCount).padStart(2, '0')}
          valueColor={activeCount > 0 ? 'text-error' : 'text-success'}
          subtext={activeCount > 0 ? t('dashboard.highPriorityCount', { count: activeCount }) : t('dashboard.allClear')}
        />
        <KpiCard
          icon="task_alt"
          iconBg="bg-primary/15"
          iconColor="text-primary"
          label={t('dashboard.resolved')}
          value={resolvedCount}
          subtext={t('dashboard.resolvedRatio', { resolved: resolvedCount, total: incList.length })}
        />
        <KpiCard
          icon="monitor_heart"
          iconBg={healthPct >= 80 ? 'bg-success-container/50' : 'bg-tertiary-container/50'}
          iconColor={healthPct >= 80 ? 'text-success' : 'text-tertiary'}
          label={t('dashboard.systemHealth')}
          value={`${healthPct}%`}
          valueColor={healthPct >= 80 ? 'text-success' : 'text-tertiary'}
          subtext={t('dashboard.healthyNodes', { online: onlineCount })}
        />
      </section>

      {/* Main Content */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        {/* Live Fleet */}
        <section className="lg:col-span-8 tonal-card rounded-2xl overflow-hidden">
          <div className="px-5 py-4 border-b border-outline-variant flex items-center justify-between">
            <div className="flex items-center gap-2.5">
              <span className="material-symbols-outlined text-primary text-[20px]">hub</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('dashboard.fleetTitle')}</h2>
            </div>
            <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold bg-success-container/50 text-success">
              <span className="w-1.5 h-1.5 rounded-full bg-success animate-pulse" />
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
                      className="w-full text-left p-4 flex items-center justify-between gap-3 hover:bg-surface-container-low transition-colors"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className={`w-2 h-2 rounded-full ${online ? 'bg-success' : 'bg-error'}`} />
                          <span className="font-mono text-sm font-semibold text-on-surface truncate">{n.name || n.node_id}</span>
                        </div>
                        <div className="text-xs text-on-surface-variant mt-1">
                          {n.os} · {activeSvc}/{svcs.length} {t('dashboard.services').toLowerCase()} · {formatRelativeTime(n.last_seen)}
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
                          onClick={() => navigate(`/nodes/${n.node_id}`)}
                          className="hover:bg-surface-container-low cursor-pointer transition-colors"
                        >
                          <td className="py-3.5 px-5 font-mono font-medium text-on-surface">{n.name || n.node_id}</td>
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

          <div className="px-5 py-3 border-t border-outline-variant bg-surface-container-low/40 flex justify-end">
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
        <section className="lg:col-span-4 tonal-card rounded-2xl p-5 flex flex-col justify-between gap-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <span className="material-symbols-outlined text-primary text-[20px]">security</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('dashboard.securityPulse')}</h2>
            </div>
            <span className="text-xs text-on-surface-variant">{t('dashboard.eventsCount', { count: incList.length })}</span>
          </div>

          {incList.length === 0 ? (
            <div className="py-10 flex flex-col items-center text-center gap-2 text-on-surface-variant">
              <span className="material-symbols-outlined text-success text-[32px]">verified_user</span>
              <p className="text-xs">{t('dashboard.noEvents')}</p>
            </div>
          ) : (
            <div className="space-y-3">
              {incList.slice(0, 5).map((inc) => (
                <button
                  key={inc.id}
                  type="button"
                  onClick={() => navigate(`/incidents/${inc.id}`)}
                  className="w-full text-left p-3 rounded-xl bg-surface-container-low hover:bg-surface-container border border-outline-variant/60 transition-colors"
                >
                  <div className="flex items-center justify-between gap-2 mb-1">
                    <Badge variant={inc.status === 'resolved' ? 'resolved' : 'critical'}>{inc.status}</Badge>
                    <span className="text-[11px] text-on-surface-variant">{formatRelativeTime(inc.timestamp)}</span>
                  </div>
                  <div className="text-xs font-mono text-on-surface truncate">{inc.node_id} · {inc.service}</div>
                  <div className="text-[11px] text-on-surface-variant truncate mt-0.5">{inc.log_line}</div>
                </button>
              ))}
            </div>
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
    </div>
  )
}
