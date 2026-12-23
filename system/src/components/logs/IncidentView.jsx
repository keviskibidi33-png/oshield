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
import { sanitizeSensitiveText } from '../../lib/sanitize'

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
      if (!applyAfter) {
        setTimeout(revealPlan, 50)
      }
      if (applyAfter && fresh) {
        const freshHasPlan = Array.isArray(fresh.plan) && fresh.plan.length > 0
        const freshHasAction = Boolean(fresh.proposed_action && !fresh.manual_only)
        if (freshHasPlan && !freshHasAction) {
          openManualPlanModal(fresh)
        } else if (freshHasAction) {
          setTimeout(() => {
            approvalRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
            approvalRef.current?.focus?.()
          }, 50)
        } else {
          setTimeout(revealPlan, 50)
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

  function revealPlan() {
    if (planRef.current?.tagName === 'DETAILS') planRef.current.open = true
    planRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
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
    const ok = await copyToClipboard(sanitizeSensitiveText(incident.log_line))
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
  const isClosedIncident = ['resolved', 'rejected', 'annulled', 'cancelled'].includes(incident.status)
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
    if (hasExecutableAction) {
      approvalRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
      approvalRef.current?.focus?.()
      return
    }
    if (!hasPlan) {
      await runRediagnose({ applyAfter: true })
      return
    }
    openManualPlanModal(incident)
  }

  return (
    <div className="incident-view space-y-5 pb-12">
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

      {/* Incident context */}
      <dl className="grid grid-cols-2 gap-x-5 gap-y-4 border-y border-outline-variant/75 px-1 py-4 sm:grid-cols-4">
        <div className="min-w-0">
          <dt className="text-[10px] font-semibold uppercase tracking-wide text-on-surface-variant">{t('incident.detectionTime')}</dt>
          <dd className="mt-1 truncate text-sm font-semibold text-on-surface">{formatRelativeTime(incident.timestamp)}</dd>
        </div>
        <div className="min-w-0">
          <dt className="text-[10px] font-semibold uppercase tracking-wide text-on-surface-variant">{t('incident.targetNode')}</dt>
          <dd className="mt-1">
            <button
              type="button"
              onClick={() => navigate(`/nodes/${incident.node_id}`)}
              className="max-w-full truncate text-left text-sm font-mono font-semibold text-primary hover:underline"
            >
              {incident.node_id}
            </button>
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-[10px] font-semibold uppercase tracking-wide text-on-surface-variant">{t('incident.involvedService')}</dt>
          <dd className="mt-1 truncate text-sm font-mono font-semibold text-on-surface">{incident.service}</dd>
        </div>
        <div className="min-w-0">
          <dt className="text-[10px] font-semibold uppercase tracking-wide text-on-surface-variant">{t('incident.attemptCount')}</dt>
          <dd className="mt-1 text-sm font-semibold text-on-surface">{incident.attempt_count || 0} / 3</dd>
        </div>
      </dl>

      {/* Diagnosis, Plan & Evidence */}
      <section className="space-y-5 border-b border-outline-variant/75 pb-6">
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
            {(hasPlan || hasExecutableAction) && (
              <button
                type="button"
                disabled={isClosedIncident || updating}
                onClick={handleApplyPlan}
                className="min-h-[42px] px-3.5 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold inline-flex items-center gap-1.5 transition-colors hover:bg-primary/90 disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-[17px]" aria-hidden="true">
                  {hasExecutableAction ? 'verified_user' : 'fact_check'}
                </span>
                <span>{hasExecutableAction ? t('incident.reviewApproval') : t('incident.reviewManualPlan')}</span>
              </button>
            )}
            <button
              type="button"
              disabled={isClosedIncident || rediagnosing || updating}
              onClick={() => runRediagnose()}
              className="min-h-[42px] px-3.5 py-2 rounded-xl border border-outline-variant bg-surface-container-lowest text-xs font-semibold text-on-surface inline-flex items-center gap-1.5 transition-colors hover:bg-surface-container disabled:opacity-50"
            >
              {rediagnosing
                ? <span className="material-symbols-outlined animate-spin text-[17px]" aria-hidden="true">progress_activity</span>
                : <AIIcon size={16} className="text-primary" />}
              <span>{rediagnosing
                ? t(hasPlan ? 'incident.rediagnosing' : 'incident.generatingPlan')
                : t(hasPlan ? 'incident.rediagnose' : 'incident.generatePlan')}</span>
            </button>
            <button
              type="button"
              onClick={() => openGuidedChat(incident)}
              className="min-h-[42px] px-3.5 py-2 rounded-xl border border-outline-variant bg-surface-container-lowest text-xs font-semibold text-on-surface inline-flex items-center gap-1.5 transition-colors hover:bg-surface-container"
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

        <div className="border-l-2 border-primary/35 bg-primary/5 px-4 py-4 space-y-3">
          <div className="flex items-center gap-2 text-[11px] font-semibold uppercase tracking-wider text-primary">
            <AIIcon size={15} />
            {t('incident.aiSummaryLabel')}
          </div>
          <p className="text-sm md:text-[15px] text-on-surface leading-relaxed font-medium">
            {incident.diagnosis || '-'}
          </p>
        </div>

        {incident.verification && (
          <div className="flex items-start gap-2.5 rounded-xl border border-success/35 bg-success-container/20 px-4 py-3">
            <span className="material-symbols-outlined text-success text-[18px] mt-0.5">fact_check</span>
            <div className="space-y-0.5">
              <div className="text-[10px] font-semibold uppercase tracking-wider text-success">{t('incident.verificationTitle')}</div>
              <p className="text-xs md:text-sm text-on-surface leading-relaxed">{sanitizeSensitiveText(incident.verification)}</p>
            </div>
          </div>
        )}

        {hasPlan ? (
          <details ref={planRef} className="incident-disclosure scroll-mt-24 border-y border-outline-variant/80">
            <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 py-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/35">
              <span className="min-w-0">
                <span className="block text-sm font-semibold text-on-surface">{t('incident.planTitle')}</span>
                <span className="mt-0.5 block text-[11px] text-on-surface-variant">
                  {t('incident.planStepsCount', { count: planSteps.length })}
                </span>
              </span>
              <span className="flex shrink-0 items-center gap-3">
                <span className={`hidden items-center gap-1.5 text-[11px] font-semibold sm:inline-flex ${
                  hasExecutableAction ? 'text-primary' : 'text-tertiary'
                }`}>
                  <span className="material-symbols-outlined text-[15px]" aria-hidden="true">{hasExecutableAction ? 'verified_user' : 'handyman'}</span>
                  {hasExecutableAction ? t('incident.planAutomatedBadge') : t('incident.planManualBadge')}
                </span>
                <span className="material-symbols-outlined incident-disclosure-chevron text-on-surface-variant" aria-hidden="true">expand_more</span>
              </span>
            </summary>
            <ol className="divide-y divide-outline-variant/70 border-t border-outline-variant/70 pb-2">
              {planSteps.map((step, idx) => (
                <li key={idx} className="flex gap-4 py-3 first:pt-4 last:pb-2">
                  <span className="pt-0.5 font-mono text-[11px] font-semibold text-primary">{String(idx + 1).padStart(2, '0')}</span>
                  <p className="min-w-0 text-sm leading-6 text-on-surface">{step}</p>
                </li>
              ))}
            </ol>
          </details>
        ) : (
          <div ref={planRef} className="scroll-mt-24 border-y border-outline-variant/80 py-4">
            <h3 className="text-sm font-semibold text-on-surface">{t('incident.planTitle')}</h3>
            <p className="mt-1 text-sm leading-6 text-on-surface-variant">{t('incident.planEmpty')}</p>
          </div>
        )}

        {incident.remediation?.length > 0 && (
          <details className="incident-disclosure border-b border-outline-variant/70">
            <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 py-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/35">
              <span className="flex items-center gap-2 text-sm font-semibold text-on-surface">
                <span className="material-symbols-outlined text-[17px] text-primary" aria-hidden="true">fingerprint</span>
                {t('incident.evidenceTitle')}
              </span>
              <span className="flex shrink-0 items-center gap-3">
                <span className="material-symbols-outlined incident-disclosure-chevron text-on-surface-variant" aria-hidden="true">expand_more</span>
              </span>
            </summary>
            <ol className="divide-y divide-outline-variant/70 border-t border-outline-variant/70">
              {incident.remediation.map((step, idx) => (
                <li key={idx} className="flex items-start gap-2.5 py-3 text-sm leading-relaxed text-on-surface">
                  <span className="material-symbols-outlined mt-0.5 shrink-0 text-[16px] text-primary" aria-hidden="true">fact_check</span>
                  <span className="min-w-0 break-words">{step}</span>
                </li>
              ))}
            </ol>
          </details>
        )}

        <details className="incident-disclosure border-b border-outline-variant/70">
          <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 py-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/35">
            <span className="flex items-center gap-2 text-sm font-semibold text-on-surface">
              <span className="material-symbols-outlined text-[17px] text-primary" aria-hidden="true">terminal</span>
              {t('incident.recordsTitle')}
            </span>
            <span className="material-symbols-outlined incident-disclosure-chevron text-on-surface-variant" aria-hidden="true">expand_more</span>
          </summary>
          <div className="space-y-3 border-t border-outline-variant/70 py-3">
            <div className="flex items-center justify-between gap-2">
              <h4 className="text-xs font-semibold uppercase text-on-surface-variant">{t('incident.rawLogTitle')}</h4>
              <button
                type="button"
                onClick={copySanitizedLog}
                className="min-h-[36px] px-2.5 py-1 rounded-lg border border-outline-variant text-[11px] font-semibold text-on-surface-variant hover:text-on-surface hover:bg-surface-container inline-flex items-center gap-1 transition-colors"
              >
                <span className="material-symbols-outlined text-[14px]" aria-hidden="true">{copiedLog ? 'check' : 'content_copy'}</span>
                {copiedLog ? t('common.copied') : t('incident.copyLog')}
              </button>
            </div>
            <pre className="border-y border-outline-variant/75 bg-surface-container-low/40 px-3.5 py-3 font-mono text-xs text-on-surface overflow-x-auto whitespace-pre-wrap">
              {sanitizeSensitiveText(incident.log_line)}
            </pre>

            {incident.context_logs && (
              <div className="space-y-2 pt-2">
                <h4 className="text-xs font-semibold uppercase text-on-surface-variant">{t('incident.contextLogsTitle')}</h4>
                <pre className="max-h-64 overflow-auto whitespace-pre-wrap border-y border-outline-variant/75 bg-surface-container-low/30 px-3.5 py-3 font-mono text-xs text-on-surface-variant">
                  {sanitizeSensitiveText(incident.context_logs)}
                </pre>
              </div>
            )}
          </div>
        </details>
      </section>

      <section ref={approvalRef} tabIndex={-1} aria-label={t('approval.proposedAction')} className="scroll-mt-24 space-y-3 border-b border-outline-variant/75 pb-6 focus:outline-none">
        <h2 className="text-xs font-semibold uppercase tracking-[.15em] text-on-surface-variant">{t('approvals.eyebrow')}</h2>
        <ApprovalSheet incident={incident} onCompleted={handleApprovalCompleted} />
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
