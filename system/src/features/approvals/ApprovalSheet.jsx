import { useState } from 'react'
import { api } from '../../lib/api'
import { buildSignedApproval } from '../../lib/deviceKey'

const HIGH_RISK_ACTIONS = new Set(['systemd.restart', 'vm.start', 'vm.reboot'])

export function ApprovalSheet({ incident, onCompleted }) {
  const [totpCode, setTotpCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [statusMsg, setStatusMsg] = useState('')

  const actionId = incident?.proposed_action
  if (!actionId || incident?.manual_only) {
    return (
      <div className="tonal-card p-4 border border-outline-variant/40 rounded-xl">
        <p className="text-sm text-on-surface-variant">
          Sin acción automática del catálogo. Sigue los pasos de revisión manual.
        </p>
      </div>
    )
  }

  const requiresTotp = HIGH_RISK_ACTIONS.has(actionId)

  async function handleApprove() {
    setError('')
    setStatusMsg('')
    if (requiresTotp && totpCode.trim().length !== 6) {
      setError('Ingresa el código TOTP de 6 dígitos para acciones de riesgo alto.')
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
      await api.post('/approvals', {
        ...signed,
        totp_code: totpCode.trim(),
      })
      setStatusMsg('Aprobación firmada y encolada para el agente.')
      if (onCompleted) onCompleted('approved')
    } catch (e) {
      setError(e.message || 'No se pudo aprobar la acción')
    } finally {
      setBusy(false)
    }
  }

  async function handleReject() {
    setError('')
    setBusy(true)
    try {
      await api.post(`/approvals/${incident.id}/reject`, {})
      setStatusMsg('Remediación rechazada.')
      if (onCompleted) onCompleted('rejected')
    } catch (e) {
      setError(e.message || 'No se pudo rechazar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="glass-card p-5 rounded-2xl border border-primary/30 space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div>
          <span className="text-xs uppercase tracking-wider text-primary font-semibold">
            Acción propuesta
          </span>
          <h3 className="text-lg font-mono font-bold text-on-surface">{actionId}</h3>
        </div>
        <span className={`px-2.5 py-1 rounded-full text-xs font-semibold ${requiresTotp ? 'bg-error/20 text-error' : 'bg-amber-500/20 text-amber-300'}`}>
          {requiresTotp ? 'Riesgo Alto (Biometría + TOTP)' : 'Riesgo Medio (Biometría)'}
        </span>
      </div>

      <div className="bg-surface-container-lowest rounded-lg p-3 font-mono text-xs text-on-surface-variant overflow-x-auto">
        {JSON.stringify(incident.proposed_params || {}, null, 2)}
      </div>

      {requiresTotp && (
        <div>
          <label className="block text-xs text-on-surface-variant mb-1" htmlFor="totp-input">
            Código TOTP (6 dígitos)
          </label>
          <input
            id="totp-input"
            type="text"
            inputMode="numeric"
            maxLength={6}
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
            placeholder="000000"
            className="w-full px-3 py-2 rounded-lg bg-surface-container border border-outline-variant text-on-surface font-mono tracking-widest"
          />
        </div>
      )}

      {error && <p className="text-xs text-error font-medium">{error}</p>}
      {statusMsg && <p className="text-xs text-emerald-400 font-medium">{statusMsg}</p>}

      <div className="flex gap-3 pt-1">
        <button
          type="button"
          onClick={handleApprove}
          disabled={busy}
          className="flex-1 py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
        >
          {busy ? 'Firmando...' : 'Aprobar y Ejecutar'}
        </button>
        <button
          type="button"
          onClick={handleReject}
          disabled={busy}
          className="py-2.5 px-4 rounded-xl border border-outline-variant text-on-surface-variant text-sm disabled:opacity-50"
        >
          Rechazar
        </button>
      </div>
    </div>
  )
}
