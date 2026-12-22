import { useState, useCallback, useMemo, useRef } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { usePolling } from '../../hooks/useApi'
import { api } from '../../lib/api'
import { copyToClipboard } from '../../lib/clipboard'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../shared/AIIcon'
import { Modal } from '../shared/Modal'
import { ApprovalSheet } from '../../features/approvals/ApprovalSheet'
import { Badge } from '../shared/Badge'

export function IncidentView({ onOpenChat }) {
  const { id: incidentId } = useParams()
  const navigate = useNavigate()
  const { t, formatRelativeTime, formatDateTime } = useI18n()
  const [updating, setUpdating] = useState(false)
  const [statusErr, setStatusErr] = useState('')
  const [statusMsg, setStatusMsg] = useState('')
  const [rediagnosing, setRediagnosing] = useState(false)
  const [rediagnoseErr, setRediagnoseErr] = useState('')
  const [rediagnoseMsg, setRediagnoseMsg] = useState('')
  const [showPlanDetails, setShowPlanDetails] = useState(false)
  const [planModalIncident, setPlanModalIncident] = useState(null)
  const [checkedSteps, setCheckedSteps] = useState({})
  const [copiedLog, setCopiedLog] = useState(false)
  const approvalRef = useRef(null)
  const planRef = useRef(null)

  const fetchIncidents = useCallback(() => api.get('/incidents'), [])
  const { data: incidents, loading, refetch } = usePolling(fetchIncidents, 5000)

  const incident = useMemo(() => {
    if (!incidents || !incidentId) return null
    return incidents.find((i) => i.id === incidentId) || null
  }, [incidents, incidentId])

  async function handleStatusChange(newStatus) {
    if (!incident || updating) return
    setUpdating(true)
    setStatusErr('')
    setStatusMsg('')
    try {
      await api.put(`/incidents/${incident.id}`, { status: newStatus })
      await refetch()
      setStatusMsg(t('incident.statusUpdated'))
    } catch (err) {
      setStatusErr(err.message || t('incident.statusError'))
    } finally {
      setUpdating(false)
    }
  }

  async function runRediagnose({ applyAfter = false } = {}) {
    if (!incident || rediagnosing) return null
    setRediagnosing(true)
    setRediagnoseErr('')
    setRediagnoseMsg('')
    try {
      const res = await api.post(`/incidents/${incidentId}/rediagnose`, {}, 30000)
      await refetch()
      setRediagnoseMsg(t('incident.rediagnoseSuccess'))
      const fresh = res?.incident || null
      if (applyAfter && fresh) {
        const freshHasPlan = Array.isArray(fresh.plan) && fresh.plan.length > 0
        const freshHasAction = Boolean(fresh.proposed_action && !fresh.manual_only)
        if (freshHasPlan && !freshHasAction) {
          openManualPlanModal(fresh)
        } else if (freshHasAction) {
          setShowPlanDetails(true)
          setTimeout(() => {
            approvalRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
            approvalRef.current?.focus?.()
          }, 50)
        } else {
          setShowPlanDetails(true)
          setTimeout(() => planRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' }), 50)
        }
      }
      return res
    } catch (err) {
      setRediagnoseErr(err.message || t('incident.rediagnoseError'))
      return null
    } finally {
      setRediagnosing(false)
    }
  }

  function openManualPlanModal(target) {
    const steps = Array.isArray(target?.plan) ? target.plan : []
    const initial = {}
    steps.forEach((_, idx) => { initial[idx] = false })
    setCheckedSteps(initial)
    setPlanModalIncident(target)
  }

  function openGuidedChat(target = incident) {
    if (!target) return
    const ctx = {
      id: target.id,
      node_id: target.node_id,
      service: target.service,
      diagnosis: target.diagnosis,
      plan: target.plan || [],
    }
    if (onOpenChat && window.innerWidth >= 768) {
      onOpenChat(ctx)
    } else {
      navigate('/assistant', { state: { incidentContext: ctx } })
    }
  }

  async function confirmManualPlan() {
    const target = planModalIncident
    if (!target || updating) return
    const steps = Array.isArray(target.plan) ? target.plan : []
    const allChecked = steps.length > 0 && steps.every((_, idx) => checkedSteps[idx])
    if (!allChecked) {
      setStatusErr(t('incident.checkAllSteps'))
      return
    }
    setUpdating(true)
    setStatusErr('')
    setStatusMsg('')
    try {
      await api.put(`/incidents/${target.id}`, { status: 'resolved' })
      await refetch()
      setPlanModalIncident(null)
      setStatusMsg(t('incident.manualPlanCompleted'))
    } catch (err) {
      setStatusErr(err.message || t('incident.statusError'))
    } finally {
      setUpdating(false)
    }
  }

  async function handleApprovalCompleted(status, action) {
    await refetch()
    if (status === 'approved') {
      setStatusMsg(t('incident.approvalQueued'))
      window.dispatchEvent(new CustomEvent('ozyshield:action-queued', { detail: action || null }))
    } else if (status === 'rejected') {
      setStatusMsg(t('approval.rejectedSuccess'))
    }
  }

  async function copySanitizedLog() {
    const ok = await copyToClipboard(incident.log_line || '')
    if (ok) {
      setCopiedLog(true)
      setTimeout(() => setCopiedLog(false), 2000)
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

  const statusVariant =
    incident.status === 'resolved'
      ? 'resolved'
      : incident.status === 'acknowledged'
        ? 'acknowledged'
        : incident.status === 'annulled' || incident.status === 'rejected' || incident.status === 'cancelled'
          ? 'offline'
          : incident.status === 'approved' || incident.status === 'awaiting_approval'
            ? 'warning'
            : 'critical'
  const isClosedIncident = ['resolved', 'rejected', 'annulled'].includes(incident.status)
  const planSteps = Array.isArray(incident.plan) ? incident.plan : []
  const hasPlan = planSteps.length > 0
  const hasExecutableAction = Boolean(incident.proposed_action && !incident.manual_only)
  const allManualStepsChecked = Boolean(planModalIncident?.plan?.length) &&
    planModalIncident.plan.every((_, idx) => checkedSteps[idx])

  async function handleApplyPlan() {
    if (!incident || rediagnosing || updating) return
    if (isClosedIncident) {
      setStatusErr(t('incident.closedNoApply'))
      return
    }
    if (!hasPlan) {
      await runRediagnose({ applyAfter: true })
      return
    }
    if (hasExecutableAction) {
      setShowPlanDetails(true)
      approvalRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
      approvalRef.current?.focus?.()
      return
    }
    openManualPlanModal(incident)
  }

  return (
    <div className="space-y-5 pb-12">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={() => navigate('/logs')}
            aria-label={t('incident.back')}
            className="min-w-[40px] min-h-[40px] rounded-xl border border-outline-variant flex items-center justify-center text-on-surface hover:bg-surface-container"
          >
            <span className="material-symbols-outlined text-[20px]">arrow_back</span>
          </button>
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <h1 className="text-lg md:text-xl font-bold font-mono text-on-surface">{incident.id}</h1>
              <Badge variant={statusVariant}>{incident.status}</Badge>
            </div>
            <p className="text-xs text-on-surface-variant mt-0.5">{formatDateTime(incident.timestamp)}</p>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('acknowledged')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl border border-outline-variant bg-surface-container-lowest text-xs font-semibold text-on-surface inline-flex items-center gap-1.5 transition-all hover:bg-surface-container hover:-translate-y-0.5 active:translate-y-0 disabled:opacity-50 disabled:hover:translate-y-0"
          >
            <span className="material-symbols-outlined text-[17px] text-primary">visibility</span>
            {t('incident.acknowledge')}
          </button>
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('resolved')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl bg-success-container/40 text-success border border-success/30 text-xs font-semibold inline-flex items-center gap-1.5 transition-all hover:bg-success-container/60 hover:-translate-y-0.5 active:translate-y-0 disabled:opacity-50 disabled:hover:translate-y-0"
          >
            <span className="material-symbols-outlined text-[17px]">task_alt</span>
            {t('incident.resolve')}
          </button>
          <button
            type="button"
            disabled={updating}
            onClick={() => handleStatusChange('annulled')}
            className="min-h-[42px] px-3.5 py-2 rounded-xl border border-error/30 bg-error-container/10 text-error text-xs font-semibold inline-flex items-center gap-1.5 transition-all hover:bg-error-container/25 hover:-translate-y-0.5 active:translate-y-0 disabled:opacity-50 disabled:hover:translate-y-0"
          >
            <span className="material-symbols-outlined text-[17px]">block</span>
            {t('incident.annul')}
          </button>
        </div>
      </div>

      {statusErr && (
        <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">{statusErr}</p>
      )}
      {statusMsg && (
        <p className="text-xs text-success bg-success/10 border border-success/30 rounded-xl px-3 py-2">{statusMsg}</p>
      )}

      {/* HITL Approval Sheet */}
      <div ref={approvalRef} tabIndex={-1} className="focus:outline-none">
        <ApprovalSheet incident={incident} onCompleted={handleApprovalCompleted} />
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

      {/* Diagnosis, Plan & Evidence */}
      <section className="relative overflow-hidden tonal-card p-5 md:p-6 rounded-2xl space-y-5">
        <div className="absolute inset-x-0 top-0 h-1 bg-gradient-to-r from-primary via-tertiary to-primary/30" />
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-2xl bg-gradient-to-br from-primary/20 to-tertiary/15 border border-primary/25 flex items-center justify-center flex-shrink-0">
              <AIIcon size={22} className="text-primary" />
            </div>
            <div>
              <h2 className="text-base md:text-lg font-bold text-on-surface">{t('incident.diagnosisTitle')}</h2>
              <p className="text-[11px] md:text-xs text-on-surface-variant mt-0.5">{t('incident.diagnosisSubtitle')}</p>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => {
                const next = !showPlanDetails
                setShowPlanDetails(next)
                if (next) {
                  planRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
                  planRef.current?.focus?.()
                }
              }}
              className="min-h-[40px] px-3 py-2 rounded-xl border border-outline-variant bg-surface-container-low text-xs font-semibold text-on-surface inline-flex items-center gap-1.5 transition-all hover:bg-surface-container hover:-translate-y-0.5 active:translate-y-0"
            >
              <span className="material-symbols-outlined text-[17px] text-on-surface-variant">{showPlanDetails ? 'visibility_off' : 'receipt_long'}</span>
              <span>{showPlanDetails ? t('incident.hidePlanDetails') : t('incident.reviewPlan')}</span>
            </button>
            <button
              type="button"
              disabled={isClosedIncident || rediagnosing || updating}
              onClick={handleApplyPlan}
              className="min-h-[40px] px-3.5 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold inline-flex items-center gap-1.5 shadow-sm transition-all hover:opacity-95 hover:-translate-y-0.5 hover:shadow-md active:translate-y-0 disabled:opacity-50 disabled:hover:translate-y-0 disabled:hover:shadow-sm"
            >
              <span className={`material-symbols-outlined text-[17px] ${rediagnosing ? 'animate-spin' : ''}`}>{rediagnosing ? 'progress_activity' : 'rocket_launch'}</span>
              <span>{rediagnosing ? t('incident.generatingPlan') : t('incident.applyPlan')}</span>
            </button>
            <button
              type="button"
              disabled={rediagnosing}
              onClick={() => runRediagnose()}
              className="min-h-[40px] px-3 py-2 rounded-xl border border-primary/30 bg-primary/10 text-primary text-xs font-semibold inline-flex items-center gap-1.5 transition-all hover:bg-primary/15 hover:-translate-y-0.5 active:translate-y-0 disabled:opacity-50 disabled:hover:translate-y-0"
            >
              <AIIcon size={16} className={rediagnosing ? 'animate-pulse' : ''} />
              <span>{rediagnosing ? t('incident.rediagnosing') : t('incident.rediagnose')}</span>
            </button>
            <button
              type="button"
              onClick={() => openGuidedChat(incident)}
              className="min-h-[40px] px-3 py-2 rounded-xl border border-outline-variant bg-surface-container-low text-xs font-semibold text-on-surface inline-flex items-center gap-1.5 transition-all hover:bg-surface-container hover:-translate-y-0.5 active:translate-y-0"
            >
              <AIIcon size={16} className="text-primary" />
              <span>{t('incident.openGuidedChat')}</span>
            </button>
          </div>
        </div>

        {rediagnoseErr && (
          <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2 flex items-start gap-2">
            <span className="material-symbols-outlined text-[16px]">error</span>
            {rediagnoseErr}
          </p>
        )}
        {rediagnoseMsg && (
          <p className="text-xs text-success bg-success/10 border border-success/30 rounded-xl px-3 py-2 flex items-center gap-2">
            <span className="material-symbols-outlined text-[16px]">check_circle</span>
            {rediagnoseMsg}
          </p>
        )}

        <div className="rounded-2xl bg-gradient-to-br from-primary/10 via-surface-container-low to-tertiary/5 border border-primary/15 p-4 space-y-3">
          <div className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-wider text-primary">
            <AIIcon size={15} />
            {t('incident.aiSummaryLabel')}
          </div>
          <p className="text-sm md:text-[15px] text-on-surface leading-relaxed font-medium">
            {incident.diagnosis || '—'}
          </p>
          <div className="flex flex-wrap gap-1.5">
            {hasExecutableAction ? (
              <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-[10px] font-semibold bg-primary/15 text-primary border border-primary/25">
                <span className="material-symbols-outlined text-[13px]">verified_user</span>
                {t('incident.planAutomatedBadge')}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-[10px] font-semibold bg-tertiary-container/30 text-tertiary border border-tertiary/25">
                <span className="material-symbols-outlined text-[13px]">handyman</span>
                {t('incident.planManualBadge')}
              </span>
            )}
            <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-[10px] font-semibold bg-surface-container-lowest/70 text-on-surface-variant border border-outline-variant">
              <span className="material-symbols-outlined text-[13px]">schedule</span>
              {formatRelativeTime(incident.timestamp)}
            </span>
          </div>
        </div>

        <div
          ref={planRef}
          tabIndex={-1}
          className="rounded-2xl bg-surface-container-low border border-outline-variant overflow-hidden focus:outline-none focus:ring-2 focus:ring-primary/30 transition-shadow"
        >
          <div className="px-4 py-3 border-b border-outline-variant/70 bg-surface-container-lowest/60 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2.5">
              <div className="w-8 h-8 rounded-xl bg-primary/15 text-primary flex items-center justify-center flex-shrink-0">
                <AIIcon size={17} />
              </div>
              <div>
                <div className="text-xs md:text-sm font-semibold text-on-surface">{t('incident.planTitle')}</div>
                {hasPlan && (
                  <div className="text-[10px] text-on-surface-variant">{t('incident.planStepsCount', { count: planSteps.length })}</div>
                )}
              </div>
            </div>
            <span className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-[10px] font-semibold border ${
              hasExecutableAction
                ? 'bg-primary/15 text-primary border-primary/30'
                : 'bg-tertiary-container/30 text-tertiary border-tertiary/30'
            }`}>
              <span className="material-symbols-outlined text-[13px]">{hasExecutableAction ? 'verified_user' : 'handyman'}</span>
              {hasExecutableAction ? t('incident.planAutomatedBadge') : t('incident.planManualBadge')}
            </span>
          </div>

          <div className="p-4 space-y-3">
            {hasPlan ? (
              <ol className="space-y-0">
                {planSteps.map((step, idx) => (
                  <li key={idx} className="flex gap-3">
                    <div className="flex flex-col items-center flex-shrink-0">
                      <span className="w-6 h-6 rounded-full bg-primary/15 border border-primary/30 text-primary text-[11px] font-bold flex items-center justify-center">
                        {idx + 1}
                      </span>
                      {idx < planSteps.length - 1 && <span className="w-px flex-1 bg-primary/20 my-1 min-h-[10px]" />}
                    </div>
                    <p className={`text-xs md:text-[13px] text-on-surface leading-relaxed min-w-0 ${idx < planSteps.length - 1 ? 'pb-3' : ''}`}>
                      {step}
                    </p>
                  </li>
                ))}
              </ol>
            ) : (
              <div className="flex flex-col sm:flex-row sm:items-center gap-3">
                <div className="flex items-center gap-2.5 text-xs text-on-surface-variant flex-1">
                  <span className="material-symbols-outlined text-[20px] text-tertiary">pending_actions</span>
                  {t('incident.planEmpty')}
                </div>
                <button
                  type="button"
                  disabled={rediagnosing || isClosedIncident}
                  onClick={() => runRediagnose()}
                  className="min-h-[38px] px-3.5 py-1.5 rounded-lg border border-primary/40 text-primary text-xs font-semibold hover:bg-primary/10 disabled:opacity-50 inline-flex items-center gap-1.5"
                >
                  <AIIcon size={15} />
                  {rediagnosing ? t('incident.generatingPlan') : t('incident.generatePlan')}
                </button>
              </div>
            )}

            {showPlanDetails && (
              <div className="pt-3 border-t border-outline-variant space-y-2.5">
                {hasExecutableAction ? (
                  <div className="space-y-2">
                    <div className="flex flex-wrap items-center gap-2 text-xs">
                      <span className="text-on-surface-variant">{t('approval.proposedAction')}:</span>
                      <code className="font-mono text-primary bg-primary/10 border border-primary/20 rounded-lg px-2 py-0.5">{incident.proposed_action}</code>
                    </div>
                    <div>
                      <div className="text-on-surface-variant mb-1 text-[11px] font-semibold uppercase">{t('incident.planParams')}</div>
                      <pre className="p-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant font-mono text-[11px] text-on-surface overflow-x-auto">
                        {JSON.stringify(incident.proposed_params || {}, null, 2)}
                      </pre>
                    </div>
                  </div>
                ) : (
                  <p className="flex items-start gap-2 text-xs text-on-surface-variant leading-relaxed">
                    <span className="material-symbols-outlined text-[16px] text-tertiary mt-0.5">info</span>
                    {t('incident.planManualDetail')}
                  </p>
                )}
                <p className="text-[11px] text-on-surface-variant">{t('incident.planDetailsHint')}</p>
              </div>
            )}
          </div>
        </div>

        {incident.remediation?.length > 0 && (
          <div className="space-y-2.5">
            <div className="flex items-center gap-2 text-xs font-semibold uppercase text-on-surface-variant">
              <span className="material-symbols-outlined text-[16px] text-primary">fingerprint</span>
              {t('incident.evidenceTitle')}
            </div>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
              {incident.remediation.map((step, idx) => (
                <div key={idx} className="flex items-start gap-2.5 p-3 rounded-xl bg-surface-container-low border border-outline-variant text-xs text-on-surface leading-relaxed">
                  <span className="material-symbols-outlined text-[16px] text-primary mt-0.5 flex-shrink-0">fact_check</span>
                  <span className="break-words min-w-0">{step}</span>
                </div>
              ))}
            </div>
          </div>
        )}

        <div className="space-y-2">
          <div className="flex items-center justify-between gap-2 flex-wrap">
            <div className="flex items-center gap-2 text-xs font-semibold uppercase text-on-surface-variant">
              <span className="material-symbols-outlined text-[16px] text-primary">terminal</span>
              {t('incident.rawLogTitle')}
            </div>
            <button
              type="button"
              onClick={copySanitizedLog}
              className="min-h-[32px] px-2.5 py-1 rounded-lg border border-outline-variant text-[11px] font-semibold text-on-surface-variant hover:text-on-surface hover:bg-surface-container inline-flex items-center gap-1 transition-colors"
            >
              <span className="material-symbols-outlined text-[14px]">{copiedLog ? 'check' : 'content_copy'}</span>
              {copiedLog ? t('common.copied') : t('incident.copyLog')}
            </button>
          </div>
          <pre className="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant font-mono text-xs text-on-surface overflow-x-auto whitespace-pre-wrap">
            {incident.log_line}
          </pre>
        </div>

        {incident.context_logs && (
          <div className="space-y-2">
            <div className="flex items-center gap-2 text-xs font-semibold uppercase text-on-surface-variant">
              <span className="material-symbols-outlined text-[16px] text-primary">article</span>
              {t('incident.contextLogsTitle')}
            </div>
            <pre className="p-3.5 rounded-xl bg-surface-container-low border border-outline-variant font-mono text-xs text-on-surface-variant max-h-64 overflow-auto whitespace-pre-wrap">
              {incident.context_logs}
            </pre>
          </div>
        )}
      </section>

      <Modal
        open={Boolean(planModalIncident)}
        onClose={() => { if (!updating) setPlanModalIncident(null) }}
        title={t('incident.manualPlanModalTitle')}
      >
        {planModalIncident && (
          <div className="space-y-4">
            <p className="text-xs text-on-surface-variant">{t('incident.manualPlanModalHint')}</p>
            <ol className="space-y-2">
              {(planModalIncident.plan || []).map((step, idx) => (
                <li key={idx}>
                  <label className="flex items-start gap-2.5 p-2.5 rounded-xl bg-surface-container-low border border-outline-variant cursor-pointer">
                    <input
                      type="checkbox"
                      checked={Boolean(checkedSteps[idx])}
                      onChange={(e) => setCheckedSteps((prev) => ({ ...prev, [idx]: e.target.checked }))}
                      className="mt-0.5"
                    />
                    <span className="text-xs text-on-surface leading-relaxed">
                      <span className="font-mono text-on-surface-variant mr-1">{idx + 1}.</span>
                      {step}
                    </span>
                  </label>
                </li>
              ))}
            </ol>
            {!allManualStepsChecked && (
              <p className="text-[11px] text-on-surface-variant">{t('incident.checkAllSteps')}</p>
            )}
            <div className="flex flex-wrap justify-end gap-2">
              <button
                type="button"
                disabled={updating}
                onClick={() => setPlanModalIncident(null)}
                className="min-h-[44px] px-4 py-2 rounded-xl border border-outline-variant text-xs font-semibold text-on-surface hover:bg-surface-container disabled:opacity-50"
              >
                {t('common.cancel')}
              </button>
              <button
                type="button"
                disabled={updating}
                onClick={() => {
                  const target = planModalIncident
                  setPlanModalIncident(null)
                  openGuidedChat(target)
                }}
                className="min-h-[44px] px-4 py-2 rounded-xl border border-primary/40 text-primary text-xs font-semibold hover:bg-primary/10 disabled:opacity-50 flex items-center gap-1.5"
              >
                <AIIcon size={15} />
                {t('incident.openGuidedChat')}
              </button>
              <button
                type="button"
                disabled={updating || !allManualStepsChecked}
                onClick={confirmManualPlan}
                className="min-h-[44px] px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold hover:opacity-90 disabled:opacity-50"
              >
                {updating ? t('common.saving') : t('incident.confirmManualPlan')}
              </button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}
