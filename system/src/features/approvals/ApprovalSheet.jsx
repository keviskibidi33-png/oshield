import { useState } from 'react'
import { api } from '../../lib/api'
import { buildSignedApproval } from '../../lib/deviceKey'
import { useI18n } from '../../contexts/I18nContext'

const HIGH_RISK_ACTIONS = new Set(['systemd.restart', 'vm.start', 'vm.reboot'])
const CLOSED_STATUSES = new Set(['resolved', 'annulled', 'rejected'])

export function ApprovalSheet({ incident, onCompleted }) {
  const { t } = useI18n()
  const [totpCode, setTotpCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [statusMsg, setStatusMsg] = useState('')

  const actionId = incident?.proposed_action
  if (!actionId || incident?.manual_only) {
    return (
      <div className="tonal-card p-4 rounded-xl flex items-center gap-3">
        <span className="material-symbols-outlined text-on-surface-variant">fact_check</span>
        <p className="text-sm text-on-surface-variant">{t('approval.manualOnly')}</p>
      </div>
    )
  }

  const attemptCount = incident?.attempt_count || 0
  const lockedByAttempts = attemptCount >= 3
  const closed = CLOSED_STATUSES.has(incident?.status)
  if (lockedByAttempts || closed) {
    return (
      <div className="tonal-card p-4 rounded-xl flex items-center gap-3">
        <span className="material-symbols-outlined text-on-surface-variant">
          {lockedByAttempts ? 'lock' : 'task_alt'}
        </span>
        <p className="text-sm text-on-surface-variant">
          {lockedByAttempts ? t('approval.attemptLimit') : t('approval.closed')}
        </p>
      </div>
    )
  }

  if (incident?.status === 'approved' || incident?.status === 'executing') {
    return (
      <div className="tonal-card p-4 rounded-xl flex items-center gap-3">
        <span className="material-symbols-outlined text-primary">hourglass_top</span>
        <p className="text-sm text-on-surface-variant">{t('approval.pendingExecution')}</p>
      </div>
    )
  }

  const requiresTotp = HIGH_RISK_ACTIONS.has(actionId)

  async function handleApprove() {
    setError('')
    setStatusMsg('')
    if (requiresTotp && totpCode.trim().length !== 6) {
      setError(t('approval.totpRequiredError'))
      return
    }
    setBusy(true)
    try {
      const signed = await buildSignedApproval({
        incidentId: incident.id,
        nodeId: incident.node_id,
        actionId,
        params: incident.proposed_params || {},
      })
      const action = await api.post('/approvals', {
        ...signed,
        totp_code: totpCode.trim(),
      })
      setStatusMsg(t('approval.approvedSuccess'))
      setTotpCode('')
      if (onCompleted) onCompleted('approved', action)
    } catch (e) {
      if (e?.message === 'DEVICE_NOT_ENROLLED' || e?.message === 'DEVICE_KEY_MISSING') {
        setError(t('approval.deviceNotEnrolled'))
      } else {
        setError(e.message || t('common.error'))
      }
    } finally {
      setBusy(false)
    }
  }

  async function handleReject() {
    setError('')
    setBusy(true)
    try {
      await api.post(`/approvals/${incident.id}/reject`, {})
      setStatusMsg(t('approval.rejectedSuccess'))
      if (onCompleted) onCompleted('rejected')
    } catch (e) {
      setError(e.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="glass-card p-5 rounded-2xl border border-primary/30 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <div className="w-9 h-9 rounded-lg bg-primary/15 border border-primary/30 flex items-center justify-center">
            <span className="material-symbols-outlined text-primary text-[20px]">verified_user</span>
          </div>
          <div>
            <span className="text-[11px] uppercase tracking-wider text-primary font-semibold block">
              {t('approval.proposedAction')}
            </span>
            <h3 className="text-base md:text-lg font-mono font-bold text-on-surface">{actionId}</h3>
          </div>
        </div>
        <span className={`px-2.5 py-1 rounded-full text-xs font-semibold ${requiresTotp ? 'bg-error-container/40 text-error' : 'bg-tertiary-container/40 text-tertiary'}`}>
          {requiresTotp ? t('approval.riskHigh') : t('approval.riskMedium')}
        </span>
      </div>

      <div className="bg-surface-container-low border border-outline-variant rounded-lg p-3 font-mono text-xs text-on-surface overflow-x-auto">
        {JSON.stringify(incident.proposed_params || {}, null, 2)}
      </div>

      {requiresTotp && (
        <div>
          <label className="block text-xs text-on-surface-variant mb-1" htmlFor="totp-input">
            {t('approval.totpLabel')}
          </label>
          <input
            id="totp-input"
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
            placeholder="000000"
            className="w-full px-3 py-2.5 rounded-lg bg-background border border-outline-variant text-on-surface font-mono text-center text-lg tracking-widest"
          />
        </div>
      )}

      {error && <p className="text-xs text-error font-medium">{error}</p>}
      {statusMsg && <p className="text-xs text-success font-medium">{statusMsg}</p>}

      <div className="flex gap-3 pt-1">
        <button
          type="button"
          onClick={handleApprove}
          disabled={busy}
          className="flex-1 min-h-[48px] py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
        >
          {busy ? t('approval.signing') : t('approval.approveBtn')}
        </button>
        <button
          type="button"
          onClick={handleReject}
          disabled={busy}
          className="min-h-[48px] py-2.5 px-4 rounded-xl border border-outline-variant text-on-surface-variant text-sm disabled:opacity-50"
        >
          {t('approval.rejectBtn')}
        </button>
      </div>
    </div>
  )
}
