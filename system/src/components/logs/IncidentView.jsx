import { useState, useCallback, useMemo, useRef } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../shared/AIIcon'
import { ApprovalSheet } from '../../features/approvals/ApprovalSheet'
import { Badge } from '../shared/Badge'

export function IncidentView({ onOpenChat }) {
  const { id: incidentId } = useParams()
  const navigate = useNavigate()
  const { t, formatRelativeTime, formatDateTime } = useI18n()
  const [updating, setUpdating] = useState(false)
  const [rediagnosing, setRediagnosing] = useState(false)
  const [rediagnoseErr, setRediagnoseErr] = useState('')
  const [showPlanDetails, setShowPlanDetails] = useState(false)
  const approvalRef = useRef(null)

  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: incidents, loading, refetch } = usePolling(fetchIncidents, 5000)

  const incident = useMemo(() => {
    if (!incidents || !incidentId) return null
    return incidents.find((i) => i.id === incidentId) || null
  }, [incidents, incidentId])

  async function handleStatusChange(newStatus) {
    if (!incident || updating) return
    setUpdating(true)
    try {
      await api.put(`/incidents/${incident.id}`, { status: newStatus })
      await refetch()
    } finally {
      setUpdating(false)
    }
  }

  if (loading && !incidents) {
    return <div className="p-8 text-center text-xs text-on-surface-variant">{t('common.loading')}</div>
  }

  if (!incident) {
    return (
      <div className="tonal-card p-8 rounded-2xl text-center space-y-3">
        <p className="text-sm text-on-surface-variant">{t('logs.noIncidents')}</p>
        <button type="button" onClick={() => navigate('/logs')} className="text-xs font-semibold text-primary hover:underline">
          {t('incident.back')}
        </button>
      </div>
    )
  }

  return (
    <div className="space-y-5 pb-12">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={() => navigate('/logs')}
            className="min-w-[40px] min-h-[40px] rounded-xl border border-outline-variant flex items-center justify-center text-on-surface hover:bg-surface-container"
          >
            <span className="material-symbols-outlined text-[20px]">arrow_back</span>
          </button>
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-lg md:text-xl font-bold font-mono text-on-surface">{incident.id}</h1>
              <Badge variant={incident.status === 'resolved' ? 'resolved' : 'critical'}>{incident.status}</Badge>
            </div>
            <p className="text-xs text-on-surface-variant mt-0.5">{formatDateTime(incident.timestamp)}</p>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('acknowledged')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl border border-outline-variant text-xs font-semibold text-on-surface hover:bg-surface-container"
          >
            {t('incident.acknowledge')}
          </button>
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('resolved')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl bg-primary/15 text-primary border border-primary/30 text-xs font-semibold"
          >
            {t('incident.resolve')}
          </button>
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('annulled')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl border border-outline-variant text-xs font-semibold text-on-surface-variant"
          >
            {t('incident.annul')}
          </button>
        </div>
      </div>

      {/* HITL Approval Sheet */}
      <div ref={approvalRef} tabIndex={-1} className="focus:outline-none">
        <ApprovalSheet incident={incident} onCompleted={refetch} />
      </div>

      {/* 4 Summary Cards with Icons */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 md:gap-4">
        <div className="tonal-card p-4 rounded-2xl flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center flex-shrink-0">
            <span className="material-symbols-outlined">schedule</span>
          </div>
          <div className="min-w-0">
            <div className="text-[11px] text-on-surface-variant uppercase">{t('incident.detectionTime')}</div>
            <div className="text-sm font-semibold text-on-surface truncate">{formatRelativeTime(incident.timestamp)}</div>
          </div>
        </div>

        <button
          type="button"
          onClick={() => navigate(`/nodes/${incident.node_id}`)}
          className="tonal-card p-4 rounded-2xl flex items-center gap-3 text-left hover:bg-surface-container-low transition-colors"
        >
          <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center flex-shrink-0">
            <span className="material-symbols-outlined">dns</span>
          </div>
          <div className="min-w-0">
            <div className="text-[11px] text-on-surface-variant uppercase">{t('incident.targetNode')}</div>
            <div className="text-sm font-mono font-semibold text-primary truncate">{incident.node_id}</div>
          </div>
        </button>

        <div className="tonal-card p-4 rounded-2xl flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center flex-shrink-0">
            <span className="material-symbols-outlined">hub</span>
          </div>
          <div className="min-w-0">
            <div className="text-[11px] text-on-surface-variant uppercase">{t('incident.involvedService')}</div>
            <div className="text-sm font-mono font-semibold text-on-surface truncate">{incident.service}</div>
          </div>
        </div>

        <div className="tonal-card p-4 rounded-2xl flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-primary/15 text-primary flex items-center justify-center flex-shrink-0">
            <span className="material-symbols-outlined">replay</span>
          </div>
          <div className="min-w-0">
            <div className="text-[11px] text-on-surface-variant uppercase">{t('incident.attemptCount')}</div>
            <div className="text-sm font-semibold text-on-surface">{incident.attempt_count || 0} / 3</div>
          </div>
        </div>
      </div>

      {/* Diagnosis & Evidence */}
      <div className="tonal-card p-5 rounded-2xl space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <AIIcon size={20} className="text-primary" />
            <h2 className="text-base font-semibold text-on-surface">{t('incident.diagnosisTitle')}</h2>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => setShowPlanDetails((v) => !v)}
              className="min-h-[40px] px-3 py-1.5 rounded-xl border border-outline-variant bg-surface-container-low text-xs font-semibold text-on-surface hover:bg-surface-container"
            >
              {t('incident.reviewPlan')}
            </button>
            <button
              type="button"
              onClick={() => {
                approvalRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
                approvalRef.current?.focus?.()
              }}
              className="min-h-[40px] px-3 py-1.5 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:opacity-90"
            >
              {t('incident.applyPlan')}
            </button>
            <button
              type="button"
              disabled={rediagnosing}
              onClick={async () => {
                setRediagnosing(true)
                setRediagnoseErr('')
                try {
                  await api.post(`/incidents/${incidentId}/diagnose`, {}, { timeout: 30000 })
                  await refetch()
                } catch (err) {
                  setRediagnoseErr(err.message || t('incident.rediagnoseError'))
                } finally {
                  setRediagnosing(false)
                }
              }}
              className="min-h-[40px] px-3 py-1.5 rounded-xl border border-primary/30 bg-primary/10 text-primary text-xs font-semibold hover:bg-primary/15 disabled:opacity-50"
            >
              {rediagnosing ? t('incident.rediagnosing') : t('incident.rediagnose')}
            </button>
            <button
              type="button"
              onClick={() => {
                const ctx = {
                  id: incident.id,
                  node_id: incident.node_id,
                  service: incident.service,
                  diagnosis: incident.diagnosis,
                }
                if (onOpenChat && window.innerWidth >= 768) {
                  onOpenChat(ctx)
                } else {
                  navigate('/assistant', { state: { incidentContext: ctx } })
                }
              }}
              className="min-h-[40px] px-3 py-1.5 rounded-xl border border-outline-variant bg-surface-container-low text-xs font-semibold text-on-surface hover:bg-surface-container flex items-center gap-1.5"
            >
              <AIIcon size={16} className="text-primary" />
              {t('incident.openGuidedChat')}
            </button>
          </div>
        </div>
        {rediagnoseErr && (
          <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">{rediagnoseErr}</p>
        )}
        <p className="text-sm text-on-surface leading-relaxed">{incident.diagnosis || '—'}</p>
        {showPlanDetails && (
          <div className="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant text-xs text-on-surface-variant space-y-1">
            <div className="font-semibold text-on-surface">{t('incident.planDetailsTitle')}</div>
            <p>{t('incident.planDetailsHint')}</p>
          </div>
        )}

        {incident.remediation?.length > 0 && (
          <div className="space-y-2">
            <div className="text-xs font-semibold uppercase text-on-surface-variant">{t('incident.evidenceTitle')}</div>
            <ul className="space-y-1.5">
              {incident.remediation.map((step, idx) => (
                <li key={idx} className="text-xs text-on-surface bg-surface-container-low p-2.5 rounded-lg border border-outline-variant">
                  {step}
                </li>
              ))}
            </ul>
          </div>
        )}

        <div className="space-y-1.5">
          <div className="text-xs font-semibold uppercase text-on-surface-variant">{t('incident.rawLogTitle')}</div>
          <pre className="p-3 rounded-xl bg-surface-container-low border border-outline-variant font-mono text-xs text-on-surface overflow-x-auto whitespace-pre-wrap">
            {incident.log_line}
          </pre>
        </div>

        {incident.context_logs && (
          <div className="space-y-1.5">
            <div className="text-xs font-semibold uppercase text-on-surface-variant">{t('incident.contextLogsTitle')}</div>
            <pre className="p-3 rounded-xl bg-surface-container-low border border-outline-variant font-mono text-xs text-on-surface-variant max-h-64 overflow-auto whitespace-pre-wrap">
              {incident.context_logs}
            </pre>
          </div>
        )}
      </div>
    </div>
  )
}
