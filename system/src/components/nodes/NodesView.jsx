import { useState, useCallback, useMemo } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { Badge, incidentStatusVariant } from '../shared/Badge'
import { DeployAgentModal } from '../shared/DeployAgentModal'
import { sanitizeSensitiveText } from '../../lib/sanitize'

function isNodeOnline(lastSeen) {
  return Date.now() - new Date(lastSeen).getTime() < 90_000
}

export function NodesView() {
  const { id: selectedNodeId } = useParams()
  const navigate = useNavigate()
  const { t, formatRelativeTime } = useI18n()
  const [search, setSearch] = useState('')
  const [showDeploy, setShowDeploy] = useState(false)

  const fetchNodes = useCallback(() => api.get('/nodes'), [])
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: nodes, loading, error, refetch } = usePolling(fetchNodes, 5000)
  const { data: incidents } = usePolling(fetchIncidents, 5000)

  const nodeList = useMemo(() => {
    const list = nodes || []
    const q = search.trim().toLowerCase()
    if (!q) return list
    return list.filter((n) => (n.name || '').toLowerCase().includes(q) || n.node_id.toLowerCase().includes(q))
  }, [nodes, search])

  const selectedNode = useMemo(() => {
    if (!selectedNodeId || !nodes) return null
    return nodes.find((n) => n.node_id === selectedNodeId) || null
  }, [nodes, selectedNodeId])

  const nodeIncidents = useMemo(() => {
    if (!selectedNode || !incidents) return []
    return incidents.filter((i) => i.node_id === selectedNode.node_id)
  }, [selectedNode, incidents])

  if (selectedNode) {
    const online = isNodeOnline(selectedNode.last_seen)
    const services = Object.entries(selectedNode.services || {})

    return (
      <div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 space-y-6">
        <div className="flex flex-col md:flex-row md:items-center md:justify-between gap-3">
          <div className="flex items-center gap-3">
            <button
              type="button"
              onClick={() => navigate('/nodes')}
              className="min-w-[40px] min-h-[40px] rounded-xl border border-outline-variant flex items-center justify-center text-on-surface hover:bg-surface-container"
            >
              <span className="material-symbols-outlined text-[20px]">arrow_back</span>
            </button>
            <div>
              <h1 className="text-xl md:text-2xl font-bold text-on-surface font-mono">{selectedNode.name || selectedNode.node_id}</h1>
              <p className="text-xs text-on-surface-variant">{selectedNode.os} · {selectedNode.platform}</p>
            </div>
          </div>
          <Badge variant={online ? 'ok' : 'offline'}>{online ? t('common.online') : t('common.offline')}</Badge>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 border-y border-outline-variant/80 py-3 md:gap-4">
          <div className="flex items-center gap-3 px-2 py-2">
            <div className={`w-10 h-10 rounded-xl flex items-center justify-center ${online ? 'bg-success-container/50 text-success' : 'bg-error-container/50 text-error'}`}>
              <span className="material-symbols-outlined">{online ? 'wifi' : 'wifi_off'}</span>
            </div>
            <div>
              <div className="text-xs text-on-surface-variant">{t('dashboard.status')}</div>
              <div className="text-sm font-semibold text-on-surface">{online ? t('common.online') : t('common.offline')}</div>
            </div>
          </div>

          <div className="flex items-center gap-3 border-t border-outline-variant/65 px-2 py-3 sm:border-l sm:border-t-0">
            <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center">
              <span className="material-symbols-outlined">memory</span>
            </div>
            <div>
              <div className="text-xs text-on-surface-variant">{t('nodes.cpuCount')} / {t('nodes.mode')}</div>
              <div className="text-sm font-semibold text-on-surface">{selectedNode.cpu_count || 0} vCPU · {selectedNode.mode || 'dry_run'}</div>
            </div>
          </div>

          <div className="flex items-center gap-3 border-t border-outline-variant/65 px-2 py-3 sm:border-l sm:border-t-0">
            <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center">
              <span className="material-symbols-outlined">schedule</span>
            </div>
            <div>
              <div className="text-xs text-on-surface-variant">{t('dashboard.lastSeen')}</div>
              <div className="text-sm font-semibold text-on-surface">{formatRelativeTime(selectedNode.last_seen)}</div>
            </div>
          </div>
        </div>

        <section className="space-y-3 border-b border-outline-variant/80 py-5">
          <div className="flex items-center gap-2">
            <span className="material-symbols-outlined text-primary text-[20px]">deployed_code</span>
            <h2 className="text-sm font-semibold text-on-surface">{t('nodes.servicesTitle')}</h2>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {services.map(([svc, state]) => {
              const isBad = state === 'inactive' || state === 'failed'
              return (
                <div
                  key={svc}
                  className={`p-3.5 border-b flex items-center justify-between ${
                    isBad ? 'border-error/40 bg-error-container/10' : 'border-outline-variant/65'
                  }`}
                >
                  <span className="font-mono text-xs font-semibold text-on-surface">{svc}</span>
                  <Badge variant={state === 'active' ? 'ok' : isBad ? 'critical' : 'default'}>{state}</Badge>
                </div>
              )
            })}
          </div>
        </section>

        <section className="space-y-3 py-5">
          <div className="flex items-center gap-2">
            <span className="material-symbols-outlined text-primary text-[20px]">warning</span>
            <h2 className="text-sm font-semibold text-on-surface">{t('nodes.recentIncidents')}</h2>
          </div>
          {nodeIncidents.length === 0 ? (
            <p className="text-xs text-on-surface-variant py-4">{t('nodes.noNodeIncidents')}</p>
          ) : (
            <div className="space-y-2">
              {nodeIncidents.map((inc) => (
                <button
                  key={inc.id}
                  type="button"
                  onClick={() => navigate(`/incidents/${inc.id}`)}
                   className="data-row w-full text-left p-3 border-t border-outline-variant/70 hover:bg-surface-container-low flex items-center justify-between gap-3"
                >
                  <div className="min-w-0">
                    <div className="text-xs font-mono text-on-surface truncate">{sanitizeSensitiveText(inc.log_line)}</div>
                    <div className="text-[11px] text-on-surface-variant mt-0.5">{inc.service} · {formatRelativeTime(inc.timestamp)}</div>
                  </div>
                  <Badge variant={incidentStatusVariant(inc.status)}>{inc.status}</Badge>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>
    )
  }

  return (
    <div className="max-w-[1280px] mx-auto px-4 md:px-8 pt-6 md:pt-8 pb-12 space-y-5">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <h1 className="text-2xl md:text-3xl font-bold text-on-surface tracking-tight">{t('nodes.title')}</h1>
          <p className="text-xs md:text-sm text-on-surface-variant mt-0.5">{t('nodes.subtitle')}</p>
        </div>
        <button
          type="button"
          onClick={() => setShowDeploy(true)}
          className="min-h-[44px] px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold flex items-center justify-center gap-1.5"
        >
          <span className="material-symbols-outlined text-[18px]">add</span>
          {t('nodes.addDevice')}
        </button>
      </div>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-error/40 bg-error-container/40 px-4 py-3 text-sm text-on-error-container">
          <span>{t('common.connectionError')}</span>
          <button type="button" onClick={refetch} className="font-semibold underline underline-offset-2">{t('common.retry')}</button>
        </div>
      )}

      <div className="relative">
        <span className="material-symbols-outlined text-on-surface-variant text-[18px] absolute left-3 top-1/2 -translate-y-1/2">search</span>
        <input
          type="text"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          aria-label={t('nodes.searchPlaceholder')}
          placeholder={t('nodes.searchPlaceholder')}
          className="w-full pl-10 pr-4 py-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant text-sm text-on-surface outline-none focus:border-primary"
        />
      </div>

      {loading && !nodes ? (
        <div className="space-y-3" aria-label={t('common.loading')}>
          {[0, 1, 2].map((item) => <div key={item} className="h-16 animate-pulse rounded-xl border border-outline-variant bg-surface-container-low" />)}
        </div>
      ) : !Array.isArray(nodes) ? (
        <div className="tonal-card p-8 rounded-2xl text-center text-xs text-on-surface-variant">{t('common.connectionError')}</div>
      ) : nodeList.length === 0 ? (
        <div className="tonal-card p-8 rounded-2xl text-center text-xs text-on-surface-variant">{t('nodes.noNodes')}</div>
      ) : (
      <div className="overflow-hidden border-y border-outline-variant/80">
          <div className="md:hidden divide-y divide-outline-variant">
            {nodeList.map((n) => {
              const online = isNodeOnline(n.last_seen)
              return (
                <button
                  key={n.node_id}
                  type="button"
                  onClick={() => navigate(`/nodes/${n.node_id}`)}
                       className="data-row w-full text-left p-4 flex items-center justify-between gap-3 hover:bg-surface-container-low"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className={`w-2 h-2 rounded-full ${online ? 'bg-success' : 'bg-error'}`} />
                      <span className="font-mono text-sm font-semibold text-on-surface truncate">{n.name || n.node_id}</span>
                    </div>
                    <div className="text-xs text-on-surface-variant mt-1">
                      {n.os} / {n.platform} · {formatRelativeTime(n.last_seen)}
                    </div>
                  </div>
                  <Badge variant={online ? 'ok' : 'offline'}>{online ? t('common.online') : t('common.offline')}</Badge>
                </button>
              )
            })}
          </div>

          <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-left border-collapse">
              <thead>
                <tr className="border-b border-outline-variant text-[11px] uppercase tracking-wider text-on-surface-variant">
                  <th className="py-3 px-5">{t('nodes.machine')}</th>
                  <th className="py-3 px-4">{t('dashboard.status')}</th>
                  <th className="py-3 px-4">{t('nodes.platform')}</th>
                  <th className="py-3 px-4">{t('nodes.mode')}</th>
                  <th className="py-3 px-5 text-right">{t('dashboard.lastSeen')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant text-sm">
                {nodeList.map((n) => {
                  const online = isNodeOnline(n.last_seen)
                  return (
                    <tr
                      key={n.node_id}
                      tabIndex={0}
                      aria-label={n.name || n.node_id}
                      onClick={() => navigate(`/nodes/${n.node_id}`)}
                      onKeyDown={(event) => { if (event.key === 'Enter') navigate(`/nodes/${n.node_id}`) }}
                      className="data-row hover:bg-surface-container-low cursor-pointer transition-colors focus-visible:bg-surface-container-low"
                    >
                      <td className="py-3.5 px-5 font-mono font-medium text-on-surface">{n.name || n.node_id}</td>
                      <td className="py-3.5 px-4">
                        <Badge variant={online ? 'ok' : 'offline'}>{online ? t('common.online') : t('common.offline')}</Badge>
                      </td>
                      <td className="py-3.5 px-4 text-xs text-on-surface-variant">{n.os} · {n.platform}</td>
                      <td className="py-3.5 px-4 text-xs font-mono text-on-surface-variant">{n.mode || 'dry_run'}</td>
                      <td className="py-3.5 px-5 text-right text-xs text-on-surface-variant">{formatRelativeTime(n.last_seen)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}

      <DeployAgentModal open={showDeploy} onClose={() => setShowDeploy(false)} />
    </div>
  )
}
