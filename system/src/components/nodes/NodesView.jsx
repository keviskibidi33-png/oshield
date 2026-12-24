import { useState, useCallback, useMemo } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { Badge, incidentStatusVariant } from '../shared/Badge'
import { DeployAgentModal } from '../shared/DeployAgentModal'
import { Modal } from '../shared/Modal'
import { sanitizeSensitiveText } from '../../lib/sanitize'

function isNodeOnline(lastSeen) {
  return Date.now() - new Date(lastSeen).getTime() < 90_000
}

function formatBytes(bytes) {
  const value = Number(bytes) || 0
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let size = value
  let idx = 0
  while (size >= 1024 && idx < units.length - 1) {
    size /= 1024
    idx += 1
  }
  return idx === 0 ? `${Math.round(size)} ${units[idx]}` : `${size.toFixed(1)} ${units[idx]}`
}

function formatUptime(seconds) {
  const total = Math.max(0, Number(seconds) || 0)
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const mins = Math.floor((total % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h ${mins}m`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

function maxTemperature(temperatures) {
  if (!Array.isArray(temperatures) || temperatures.length === 0) return null
  return temperatures.reduce((max, item) => (item.celsius > max ? item.celsius : max), temperatures[0].celsius)
}

function topTemperatures(temperatures, limit = 5) {
  if (!Array.isArray(temperatures)) return []
  return [...temperatures].sort((a, b) => Number(b.celsius) - Number(a.celsius)).slice(0, limit)
}

function containerStateVariant(state) {
  if (state === 'running') return 'ok'
  if (state === 'paused' || state === 'restarting') return 'warning'
  if (state === 'exited' || state === 'dead') return 'critical'
  return 'default'
}

function groupDockerProjects(containers) {
  const groups = new Map()
  for (const container of containers || []) {
    const project = (container.project || '').trim()
    if (!groups.has(project)) groups.set(project, [])
    groups.get(project).push(container)
  }
  return [...groups.entries()]
    .map(([project, items]) => ({
      project,
      containers: items,
      running: items.filter((item) => item.state === 'running').length,
    }))
    .sort((a, b) => b.containers.length - a.containers.length)
}

function dockerProjectDisplayName(group, t) {
  const project = (group?.project || '').trim()
  const containers = group?.containers || []
  const coolifyResources = [...new Set(containers.map((container) => (container.coolify_resource || '').trim()).filter(Boolean))]
  if (coolifyResources.length === 1) return coolifyResources[0]
  if (!project) return t('nodes.standalone')
  const haystack = containers
    .flatMap((container) => [container.name, container.image, container.service, container.coolify_resource, container.coolify_project])
    .join(' ')
    .toLowerCase()
  const known = [
    ['ozyshield', 'OzyShield'],
    ['supabase', 'Supabase'],
    ['ozymem', 'Ozymem'],
    ['coolify', 'Coolify'],
    ['glitchtip', 'GlitchTip'],
    ['pocketbase', 'PocketBase'],
    ['garage', 'Garage'],
    ['quotes-service', 'Quotes Service'],
  ]
  for (const [needle, label] of known) {
    if (haystack.includes(needle)) return label
  }
  return project
}

function ContainerDetailList({ containers, t }) {
  return (
    <div className="space-y-2">
      {(containers || []).map((container) => (
        <div key={container.name} className="rounded-xl border border-outline-variant/70 p-3 space-y-1.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="min-w-0 break-all font-mono text-xs font-semibold text-on-surface">{sanitizeSensitiveText(container.name)}</span>
            <div className="flex flex-wrap items-center gap-1.5">
              {container.health && (
                <Badge variant={container.health === 'healthy' ? 'ok' : container.health === 'unhealthy' ? 'critical' : 'warning'}>
                  {container.health}
                </Badge>
              )}
              <Badge variant={containerStateVariant(container.state)}>{container.state}</Badge>
            </div>
          </div>
          <div className="grid grid-cols-1 gap-x-4 gap-y-1 text-[11px] text-on-surface-variant sm:grid-cols-2">
            {container.service && (
              <div><span className="font-semibold">{t('nodes.serviceLabel')}:</span> <span className="font-mono">{sanitizeSensitiveText(container.service)}</span></div>
            )}
            {container.project && (
              <div><span className="font-semibold">{t('nodes.project')}:</span> <span className="font-mono">{sanitizeSensitiveText(container.project)}</span></div>
            )}
            {container.coolify_resource && (
              <div><span className="font-semibold">{t('nodes.coolifyApp')}:</span> <span className="font-mono">{sanitizeSensitiveText(container.coolify_resource)}</span></div>
            )}
            {container.coolify_project && (
              <div><span className="font-semibold">{t('nodes.coolifyProject')}:</span> <span className="font-mono">{sanitizeSensitiveText(container.coolify_project)}</span></div>
            )}
            {container.image && (
              <div className="sm:col-span-2 truncate" title={container.image}>
                <span className="font-semibold">{t('nodes.image')}:</span> <span className="font-mono">{sanitizeSensitiveText(container.image)}</span>
              </div>
            )}
            {container.ports?.length > 0 && (
              <div className="sm:col-span-2">
                <span className="font-semibold">{t('nodes.ports')}:</span> <span className="font-mono">{container.ports.join(', ')}</span>
              </div>
            )}
          </div>
        </div>
      ))}
    </div>
  )
}

function NodeDetailModal({ detail, node, nodes, t, formatBytes, onClose, navigate }) {
  if (!detail) return null
  const containers = node?.telemetry?.docker?.containers || []
  const pve = node?.telemetry?.pve || null
  const title = detail.type === 'service'
    ? `${t('nodes.serviceDetailTitle')}: ${detail.service}`
    : detail.type === 'project'
      ? `${t('nodes.projectDetailTitle')}: ${dockerProjectDisplayName({ project: detail.project, containers: (node?.telemetry?.docker?.containers || []).filter((c) => (c.project || '').trim() === detail.project) }, t)}`
      : `${t('nodes.guestDetailTitle')}: ${detail.guest?.name || detail.guest?.id || ''}`

  let content = null
  if (detail.type === 'service') {
    const query = String(detail.service || '').toLowerCase()
    const related = containers.filter((container) =>
      [container.name, container.service, container.project, container.image]
        .some((value) => String(value || '').toLowerCase().includes(query))
    )
    const showDocker = query === 'docker' || query === 'containerd'
    const showPve = ['pveproxy', 'pvedaemon', 'pvestatd'].includes(query) || Boolean(pve)
    content = (
      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-2 text-xs text-on-surface-variant">
          <span>{t('nodes.machine')}: <span className="font-mono text-on-surface">{node.name || node.node_id}</span></span>
          <Badge variant={detail.state === 'active' ? 'ok' : detail.state === 'inactive' || detail.state === 'failed' ? 'critical' : 'default'}>{detail.state}</Badge>
        </div>
        {showDocker && containers.length > 0 ? (
          <div className="space-y-3">
            {groupDockerProjects(containers).map((group) => (
              <div key={group.project || 'standalone'} className="space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-xs font-semibold text-on-surface">
                    {dockerProjectDisplayName(group, t)}
                    {group.project && dockerProjectDisplayName(group, t) !== group.project && <span className="ml-1.5 text-[10px] font-normal text-on-surface-variant">{group.project}</span>}
                  </span>
                  <span className="text-[11px] text-on-surface-variant">{t('nodes.runningOf', { running: group.running, total: group.containers.length })}</span>
                </div>
                <ContainerDetailList containers={group.containers} t={t} />
              </div>
            ))}
          </div>
        ) : related.length > 0 ? (
          <div className="space-y-2">
            <div className="text-[11px] font-semibold uppercase tracking-wider text-on-surface-variant">{t('nodes.serviceRelated')}</div>
            <ContainerDetailList containers={related} t={t} />
          </div>
        ) : null}
        {showPve && pve?.guests?.length > 0 && (
          <div className="space-y-2">
            <div className="text-[11px] font-semibold uppercase tracking-wider text-on-surface-variant">{t('nodes.pveGuests')}</div>
            <div className="space-y-1.5">
              {pve.guests.map((guest) => (
                <div key={`${guest.type}-${guest.id}`} className="flex items-center justify-between gap-2 rounded-xl border border-outline-variant/70 px-3 py-2 text-xs">
                  <span className="font-mono text-on-surface">{guest.id} · {sanitizeSensitiveText(guest.name || t('common.unknown'))} <span className="text-[10px] uppercase text-on-surface-variant">{guest.type}</span></span>
                  <Badge variant={guest.status === 'running' ? 'ok' : 'offline'}>{guest.status}</Badge>
                </div>
              ))}
            </div>
          </div>
        )}
        {!showDocker && !showPve && related.length === 0 && (
          <p className="rounded-xl border border-outline-variant/70 bg-surface-container-low/40 px-3.5 py-3 text-xs leading-5 text-on-surface-variant">
            {t('nodes.serviceDetailEmpty')}
          </p>
        )}
      </div>
    )
  } else if (detail.type === 'project') {
    const projectContainers = containers.filter((container) => (container.project || '').trim() === detail.project)
    content = (
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-on-surface-variant">
          <span>{t('nodes.machine')}: <span className="font-mono text-on-surface">{node.name || node.node_id}</span></span>
          <span>{projectContainers.length} {t('nodes.containers').toLowerCase()}</span>
        </div>
        {detail.project && (() => {
          const group = { project: detail.project, containers: projectContainers }
          const displayName = dockerProjectDisplayName(group, t)
          return displayName !== detail.project ? (
            <div className="text-[11px] text-on-surface-variant">{t('nodes.project')}: <span className="font-mono">{detail.project}</span></div>
          ) : null
        })()}
        <ContainerDetailList containers={projectContainers} t={t} />
      </div>
    )
  } else if (detail.type === 'guest') {
    const guest = detail.guest || {}
    const linkedNode = (nodes || []).find((item) =>
      item.node_id === guest.name || item.node_id === `vm${guest.id}` || item.name === guest.name
    )
    content = (
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-3 text-xs">
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestId')}</div>
            <div className="mt-1 font-mono text-base font-bold text-on-surface">{guest.id ?? '-'}</div>
          </div>
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestType')}</div>
            <div className="mt-1 flex items-center gap-2">
              <span className="material-symbols-outlined text-[18px] text-primary" aria-hidden="true">{guest.type === 'lxc' ? 'deployed_code' : 'computer'}</span>
              <span className="text-sm font-semibold uppercase text-on-surface">{guest.type || '-'}</span>
            </div>
          </div>
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestStatus')}</div>
            <div className="mt-1"><Badge variant={guest.status === 'running' ? 'ok' : guest.status === 'paused' || guest.status === 'suspended' ? 'warning' : 'offline'}>{guest.status}</Badge></div>
          </div>
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestCPUs')}</div>
            <div className="mt-1 text-sm font-semibold text-on-surface">{guest.cpus || 0} vCPU</div>
          </div>
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestMemory')}</div>
            <div className="mt-1 text-sm font-semibold text-on-surface">{formatBytes(guest.max_memory_bytes)}</div>
          </div>
          <div className="rounded-xl border border-outline-variant/70 p-3">
            <div className="text-[10px] uppercase tracking-wider text-on-surface-variant">{t('nodes.guestDisk')}</div>
            <div className="mt-1 text-sm font-semibold text-on-surface">{formatBytes(guest.max_disk_bytes)}</div>
          </div>
        </div>
        <div className="text-xs text-on-surface-variant">
          {t('nodes.guestName')}: <span className="font-mono text-on-surface">{sanitizeSensitiveText(guest.name || t('common.unknown'))}</span>
        </div>
        {linkedNode && (
          <button
            type="button"
            onClick={() => { onClose(); navigate(`/nodes/${linkedNode.node_id}`) }}
            className="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-primary px-4 text-xs font-semibold text-on-primary hover:bg-primary/90"
          >
            <span className="material-symbols-outlined text-[17px]" aria-hidden="true">dns</span>
            {t('nodes.openNode')}: {linkedNode.name || linkedNode.node_id}
          </button>
        )}
      </div>
    )
  }

  return (
    <Modal open={Boolean(detail)} onClose={onClose} title={title}>
      {content}
    </Modal>
  )
}

export function NodesView() {
  const { id: selectedNodeId } = useParams()
  const navigate = useNavigate()
  const { t, formatRelativeTime, formatDateTime } = useI18n()
  const [search, setSearch] = useState('')
  const [showDeploy, setShowDeploy] = useState(false)
  const [detail, setDetail] = useState(null)

  const fetchNodes = useCallback(() => api.get('/nodes'), [])
  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const fetchActivity = useCallback(() => (
    selectedNodeId ? api.get(`/activity?node_id=${encodeURIComponent(selectedNodeId)}&limit=30`) : Promise.resolve([])
  ), [selectedNodeId])
  const { data: nodes, loading, error, refetch } = usePolling(fetchNodes, 5000)
  const { data: incidents } = usePolling(fetchIncidents, 5000)
  const { data: activity, loading: activityLoading } = usePolling(fetchActivity, 10000)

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
    const telemetry = selectedNode.telemetry || null
    const maxTemp = telemetry ? maxTemperature(telemetry.temperatures) : null
    const dockerContainers = telemetry?.docker?.containers || []
    const dockerProjects = groupDockerProjects(dockerContainers)
    const activityList = Array.isArray(activity) ? activity : []

    return (
      <>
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

        <section className="space-y-3 border-y border-outline-variant/80 py-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="material-symbols-outlined text-primary text-[20px]">monitor_heart</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('nodes.telemetryTitle')}</h2>
            </div>
            {telemetry?.collected_at && (
              <span className="text-[11px] text-on-surface-variant">
                {t('nodes.collectedAt')}: {formatRelativeTime(telemetry.collected_at)}
              </span>
            )}
          </div>

          {!telemetry ? (
            <p className="text-xs text-on-surface-variant py-2">{t('nodes.telemetryPending')}</p>
          ) : (
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                <div className="p-3.5 rounded-xl border border-outline-variant/70 bg-surface-container-low/40">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.cpuUsage')}</div>
                  <div className="mt-1 text-xl font-bold text-on-surface">{Number(telemetry.cpu_usage_percent || 0).toFixed(1)}%</div>
                  <div className="mt-1 text-[11px] text-on-surface-variant">
                    {t('nodes.loadAverage')}: {(telemetry.load1 || 0).toFixed(2)} / {(telemetry.load5 || 0).toFixed(2)} / {(telemetry.load15 || 0).toFixed(2)}
                  </div>
                </div>

                <div className="p-3.5 rounded-xl border border-outline-variant/70 bg-surface-container-low/40">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.memory')}</div>
                  <div className="mt-1 text-xl font-bold text-on-surface">{Number(telemetry.memory_used_percent || 0).toFixed(1)}%</div>
                  <div className="mt-1 text-[11px] text-on-surface-variant">
                    {formatBytes(telemetry.memory_used_bytes)} / {formatBytes(telemetry.memory_total_bytes)}
                  </div>
                  {telemetry.swap_used_percent > 0 && (
                    <div className="mt-0.5 text-[11px] text-on-surface-variant">
                      {t('nodes.swap')}: {Number(telemetry.swap_used_percent).toFixed(1)}%
                    </div>
                  )}
                </div>

                <div className="p-3.5 rounded-xl border border-outline-variant/70 bg-surface-container-low/40">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.temperature')}</div>
                  <div className={`mt-1 text-xl font-bold ${maxTemp !== null && maxTemp >= 80 ? 'text-error' : maxTemp !== null && maxTemp >= 65 ? 'text-tertiary' : 'text-on-surface'}`}>
                    {maxTemp !== null ? `${Number(maxTemp).toFixed(1)} °C` : '--'}
                  </div>
                  {telemetry.temperatures?.length > 0 ? (
                    <div className="mt-1 space-y-0.5">
                      {topTemperatures(telemetry.temperatures).map((reading) => (
                        <div key={reading.zone} className="text-[11px] text-on-surface-variant truncate">
                          {reading.label || reading.zone}: {Number(reading.celsius).toFixed(1)} °C
                        </div>
                      ))}
                      {telemetry.temperatures.length > 5 && (
                        <div className="text-[10px] text-on-surface-variant">
                          +{telemetry.temperatures.length - 5} {t('nodes.moreSensors')}
                        </div>
                      )}
                    </div>
                  ) : (
                    <div className="mt-1 text-[11px] text-on-surface-variant">{t('nodes.noThermalSensors')}</div>
                  )}
                </div>

                <div className="p-3.5 rounded-xl border border-outline-variant/70 bg-surface-container-low/40">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.uptime')}</div>
                  <div className="mt-1 text-xl font-bold text-on-surface">{formatUptime(telemetry.uptime_seconds)}</div>
                  <div className="mt-1 text-[11px] text-on-surface-variant">
                    {t('nodes.kernel')}: {telemetry.kernel || '--'}
                  </div>
                  <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-on-surface-variant">
                    <span>{t('nodes.systemState')}:</span>
                    <Badge variant={telemetry.system_state === 'running' ? 'ok' : telemetry.system_state === 'degraded' ? 'warning' : 'default'}>
                      {telemetry.system_state || 'unknown'}
                    </Badge>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                <div className="p-3.5 rounded-xl border border-outline-variant/70">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.disks')}</div>
                  {telemetry.disks?.length > 0 ? (
                    <div className="mt-2 space-y-2">
                      {telemetry.disks.map((disk) => (
                        <div key={disk.path} className="space-y-1">
                          <div className="flex items-center justify-between gap-2 text-xs">
                            <span className="font-mono text-on-surface truncate">{disk.path}</span>
                            <span className="font-semibold text-on-surface whitespace-nowrap">
                              {Number(disk.used_percent || 0).toFixed(1)}% · {formatBytes(disk.used_bytes)} / {formatBytes(disk.total_bytes)}
                            </span>
                          </div>
                          <div className="h-1.5 rounded-full bg-surface-container-high overflow-hidden">
                            <div
                              className={`h-full rounded-full ${disk.used_percent >= 90 ? 'bg-error' : disk.used_percent >= 80 ? 'bg-tertiary' : 'bg-primary'}`}
                              style={{ width: `${Math.min(100, Math.max(0, Number(disk.used_percent) || 0))}%` }}
                            />
                          </div>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <p className="mt-2 text-xs text-on-surface-variant">{t('nodes.telemetryPending')}</p>
                  )}
                </div>

                <div className="p-3.5 rounded-xl border border-outline-variant/70">
                  <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.failedUnits')}</div>
                  {telemetry.failed_units?.length > 0 ? (
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {telemetry.failed_units.map((unit) => (
                        <Badge key={unit} variant="critical">{unit}</Badge>
                      ))}
                    </div>
                  ) : (
                    <p className="mt-2 text-xs text-on-surface-variant">{t('nodes.noFailedUnits')}</p>
                  )}
                </div>
              </div>

              {telemetry.pve && (
                <div className="p-3.5 rounded-xl border border-outline-variant/70 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">
                      {t('nodes.pveTitle')} {telemetry.pve.version ? `· ${telemetry.pve.version}` : ''} {telemetry.pve.node ? `· ${telemetry.pve.node}` : ''}
                    </div>
                    <Badge variant="ok">{t('nodes.pveReadOnly')}</Badge>
                  </div>
                  <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                    <div>
                      <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.pveGuests')}</div>
                      {telemetry.pve.guests?.length > 0 ? (
                        <div className="mt-2 space-y-1.5">
                          {telemetry.pve.guests.map((guest) => (
                            <button
                              key={`${guest.type}-${guest.id}`}
                              type="button"
                              onClick={() => setDetail({ type: 'guest', guest })}
                              className="w-full flex items-center justify-between gap-2 text-left text-xs border-b border-outline-variant/45 pb-2 pt-1 px-1.5 -mx-1.5 rounded-lg hover:bg-surface-container-low focus-visible:bg-surface-container-low focus-visible:outline-none"
                            >
                              <span className="min-w-0 truncate text-on-surface flex items-center gap-1.5">
                                <span className="material-symbols-outlined text-[16px] text-primary" aria-hidden="true">{guest.type === 'lxc' ? 'deployed_code' : 'computer'}</span>
                                <span><span className="font-mono font-semibold">{guest.id}</span> · {guest.name || t('common.unknown')} <span className="text-[10px] uppercase text-on-surface-variant">{guest.type}</span></span>
                              </span>
                              <span className="flex items-center gap-1.5 shrink-0">
                                <Badge variant={guest.status === 'running' ? 'ok' : guest.status === 'paused' || guest.status === 'suspended' ? 'warning' : 'offline'}>
                                  {guest.status}
                                </Badge>
                                <span className="material-symbols-outlined text-[15px] text-on-surface-variant" aria-hidden="true">chevron_right</span>
                              </span>
                            </button>
                          ))}
                        </div>
                      ) : (
                        <p className="mt-2 text-xs text-on-surface-variant">{t('nodes.noPVEGuests')}</p>
                      )}
                    </div>
                    <div>
                      <div className="text-[11px] uppercase tracking-wider text-on-surface-variant">{t('nodes.pveStorage')}</div>
                      {telemetry.pve.storage?.length > 0 ? (
                        <div className="mt-2 space-y-2">
                          {telemetry.pve.storage.map((store) => (
                            <div key={store.name} className="space-y-1">
                              <div className="flex items-center justify-between gap-2 text-xs">
                                <span className="font-mono text-on-surface truncate">{store.name} <span className="text-[10px] uppercase text-on-surface-variant">{store.type}</span></span>
                                <span className="font-semibold text-on-surface whitespace-nowrap">
                                  {Number(store.used_percent || 0).toFixed(1)}% · {formatBytes(store.used_bytes)} / {formatBytes(store.total_bytes)}
                                </span>
                              </div>
                              <div className="h-1.5 rounded-full bg-surface-container-high overflow-hidden">
                                <div
                                  className={`h-full rounded-full ${store.used_percent >= 90 ? 'bg-error' : store.used_percent >= 80 ? 'bg-tertiary' : 'bg-primary'}`}
                                  style={{ width: `${Math.min(100, Math.max(0, Number(store.used_percent) || 0))}%` }}
                                />
                              </div>
                              {store.status !== 'active' && (
                                <div className="text-[10px] text-tertiary">{store.status}</div>
                              )}
                            </div>
                          ))}
                        </div>
                      ) : (
                        <p className="mt-2 text-xs text-on-surface-variant">{t('nodes.noPVEStorage')}</p>
                      )}
                    </div>
                  </div>
                </div>
              )}

              <p className="text-[11px] text-on-surface-variant">{t('nodes.readOnlyNote')}</p>
            </div>
          )}
        </section>

        <section className="space-y-3 border-b border-outline-variant/80 py-5">
          <div className="flex items-center gap-2">
            <span className="material-symbols-outlined text-primary text-[20px]">deployed_code</span>
            <h2 className="text-sm font-semibold text-on-surface">{t('nodes.servicesTitle')}</h2>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {services.map(([svc, state]) => {
              const isBad = state === 'inactive' || state === 'failed'
              return (
                <button
                  key={svc}
                  type="button"
                  onClick={() => setDetail({ type: 'service', service: svc, state })}
                  className={`p-3.5 border-b flex items-center justify-between gap-2 text-left rounded-lg transition-colors hover:bg-surface-container-low focus-visible:bg-surface-container-low focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 ${
                    isBad ? 'border-error/40 bg-error-container/10' : 'border-outline-variant/65'
                  }`}
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <span className="material-symbols-outlined text-[17px] text-on-surface-variant" aria-hidden="true">
                      {svc === 'docker' ? 'deployed_code' : ['pveproxy', 'pvedaemon', 'pvestatd'].includes(svc) ? 'dns' : 'settings_suggest'}
                    </span>
                    <span className="font-mono text-xs font-semibold text-on-surface truncate">{svc}</span>
                  </span>
                  <span className="flex items-center gap-1.5 shrink-0">
                    <Badge variant={state === 'active' ? 'ok' : isBad ? 'critical' : 'default'}>{state}</Badge>
                    <span className="material-symbols-outlined text-[16px] text-on-surface-variant" aria-hidden="true">chevron_right</span>
                  </span>
                </button>
              )
            })}
          </div>
        </section>

        {dockerContainers.length > 0 && (
          <section className="space-y-3 border-b border-outline-variant/80 py-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="material-symbols-outlined text-primary text-[20px]">apps</span>
                <h2 className="text-sm font-semibold text-on-surface">{t('nodes.appsTitle')}</h2>
              </div>
              <span className="text-[11px] text-on-surface-variant">
                {t('nodes.appsCount', { projects: dockerProjects.length, containers: dockerContainers.length })}
              </span>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
              {dockerProjects.map((group) => (
                <button
                  key={group.project || 'standalone'}
                  type="button"
                  onClick={() => setDetail({ type: 'project', project: group.project })}
                  className="rounded-xl border border-outline-variant/70 bg-surface-container-lowest/50 p-3.5 text-left space-y-2 transition-colors hover:border-primary/45 hover:bg-surface-container-low focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-mono text-xs font-semibold text-on-surface">{dockerProjectDisplayName(group, t)}</span>
                      {group.project && dockerProjectDisplayName(group, t) !== group.project && (
                        <span className="block truncate font-mono text-[10px] text-on-surface-variant">{group.project}</span>
                      )}
                    </span>
                    <span className="material-symbols-outlined text-[17px] text-on-surface-variant shrink-0" aria-hidden="true">chevron_right</span>
                  </div>
                  <div className="flex items-center gap-2 text-[11px] text-on-surface-variant">
                    <span className="inline-flex items-center gap-1"><span className="w-1.5 h-1.5 rounded-full bg-success" />{t('nodes.runningOf', { running: group.running, total: group.containers.length })}</span>
                  </div>
                  <div className="space-y-1">
                    {group.containers.slice(0, 3).map((container) => (
                      <div key={container.name} className="flex items-center justify-between gap-2 text-[11px]">
                        <span className="min-w-0 truncate font-mono text-on-surface-variant">{container.name}</span>
                        <span className={`shrink-0 ${container.state === 'running' ? 'text-success' : 'text-on-surface-variant'}`}>{container.state}</span>
                      </div>
                    ))}
                    {group.containers.length > 3 && (
                      <div className="text-[10px] text-on-surface-variant">+{group.containers.length - 3} {t('nodes.containers').toLowerCase()}</div>
                    )}
                  </div>
                </button>
              ))}
            </div>
          </section>
        )}

        <section className="space-y-3 border-b border-outline-variant/80 py-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="material-symbols-outlined text-primary text-[20px]">history</span>
              <h2 className="text-sm font-semibold text-on-surface">{t('nodes.activityTitle')}</h2>
            </div>
            <span className="text-[11px] text-on-surface-variant">{t('nodes.activitySubtitle')}</span>
          </div>
          {activityLoading && !activity ? (
            <div className="space-y-2" role="status" aria-label={t('common.loading')}>
              {[0, 1, 2].map((item) => <div key={item} className="h-12 animate-pulse rounded-xl bg-surface-container-low" />)}
            </div>
          ) : activityList.length === 0 ? (
            <p className="rounded-xl border border-outline-variant/70 bg-surface-container-low/35 px-3.5 py-3 text-xs text-on-surface-variant">{t('nodes.activityEmpty')}</p>
          ) : (
            <>
              <div className="space-y-2 md:hidden">
                {activityList.map((ev, idx) => (
                  <div key={`${ev.occurred_at}-${idx}`} className="rounded-xl border border-outline-variant/70 p-3 space-y-1.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-mono text-xs font-semibold text-on-surface">
                        {sanitizeSensitiveText(ev.user || t('common.unknown'))}
                        {ev.target_user && ev.target_user !== ev.user ? ` -> ${sanitizeSensitiveText(ev.target_user)}` : ''}
                      </span>
                      <Badge variant={ev.result === 'ok' ? 'ok' : ev.result === 'failed' || ev.result === 'denied' ? 'critical' : 'default'}>
                        {ev.kind}{ev.result ? ` / ${ev.result}` : ''}
                      </Badge>
                    </div>
                    {ev.command && <div className="break-all font-mono text-[11px] leading-5 text-on-surface">{sanitizeSensitiveText(ev.command)}</div>}
                    <div className="text-[10px] text-on-surface-variant">{formatDateTime(ev.occurred_at)} · {ev.source || 'node'}</div>
                  </div>
                ))}
              </div>
              <div className="hidden md:block overflow-x-auto">
                <table className="w-full text-left border-collapse">
                  <thead>
                    <tr className="border-b border-outline-variant text-[11px] uppercase tracking-wider text-on-surface-variant">
                      <th className="py-2.5 px-3">{t('nodes.activityWhen')}</th>
                      <th className="py-2.5 px-3">{t('nodes.activityUser')}</th>
                      <th className="py-2.5 px-3">{t('nodes.activityCommand')}</th>
                      <th className="py-2.5 px-3">{t('nodes.activityType')}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-outline-variant/70 text-xs">
                    {activityList.map((ev, idx) => (
                      <tr key={`${ev.occurred_at}-${idx}`} className="align-top hover:bg-surface-container-low/70">
                        <td className="py-2.5 px-3 whitespace-nowrap text-[11px] text-on-surface-variant">
                          {formatDateTime(ev.occurred_at)}
                          <div className="text-[10px]">{ev.source || 'node'}</div>
                        </td>
                        <td className="py-2.5 px-3 font-mono text-[11px] text-on-surface">
                          {sanitizeSensitiveText(ev.user || t('common.unknown'))}
                          {ev.target_user && ev.target_user !== ev.user && (
                            <span className="block text-[10px] text-on-surface-variant">{'-> '}{sanitizeSensitiveText(ev.target_user)}</span>
                          )}
                          {ev.workdir && <span className="block text-[10px] font-normal text-on-surface-variant">{sanitizeSensitiveText(ev.workdir)}</span>}
                        </td>
                        <td className="py-2.5 px-3 font-mono text-[11px] text-on-surface break-all max-w-[32rem]">{sanitizeSensitiveText(ev.command || '-')}</td>
                        <td className="py-2.5 px-3 whitespace-nowrap">
                          <Badge variant={ev.result === 'ok' ? 'ok' : ev.result === 'failed' || ev.result === 'denied' ? 'critical' : 'default'}>
                            {ev.kind}{ev.result ? ` / ${ev.result}` : ''}
                          </Badge>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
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
      <NodeDetailModal
        detail={detail}
        node={selectedNode}
        nodes={nodes || []}
        t={t}
        formatBytes={formatBytes}
        onClose={() => setDetail(null)}
        navigate={navigate}
      />
      </>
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
