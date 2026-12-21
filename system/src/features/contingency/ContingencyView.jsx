import { useEffect, useState } from 'react'
import { checkServerHealth, pveContingencyApi } from '../../lib/api'
import { buildSignedApproval } from '../../lib/deviceKey'

export function ContingencyView({ onRecovered }) {
  const [pveStatus, setPveStatus] = useState(null)
  const [totpCode, setTotpCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    async function load() {
      try {
        const data = await pveContingencyApi.getStatus()
        if (active) setPveStatus(data)
      } catch (e) {
        if (active) setError(e.message || 'No se pudo consultar break-glass en pve')
      }
    }
    load()

    const timer = setInterval(async () => {
      const ok = await checkServerHealth(3000)
      if (ok && active && onRecovered) onRecovered()
    }, 5000)

    return () => {
      active = false
      clearInterval(timer)
    }
  }, [onRecovered])

  async function triggerVMAction(actionId) {
    setError('')
    setMessage('')
    if (totpCode.trim().length !== 6) {
      setError('Ingresa tu código TOTP de 6 dígitos.')
      return
    }
    setBusy(true)
    try {
      const signed = await buildSignedApproval({
        incidentId: 'contingency_vm100',
        nodeId: 'pve',
        actionId,
        params: { vmid: '100' },
      })
      const res = await pveContingencyApi.sendAction({
        ...signed,
        totp_code: totpCode.trim(),
      })
      setMessage(res.output || `Acción ${actionId} enviada a pve`)
    } catch (e) {
      setError(e.message || 'Error ejecutando acción en pve')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="min-h-screen bg-background text-on-surface p-6 max-w-lg mx-auto space-y-5">
      <div className="p-4 rounded-2xl bg-error/15 border border-error/40">
        <h1 className="text-lg font-bold text-error">Modo Contingencia (pve)</h1>
        <p className="text-xs text-on-surface-variant mt-1">
          OzyShield / VM 100 no responde dentro del tailnet. Operando directamente contra el endpoint break-glass de pve (`100.86.96.123:8443`).
        </p>
      </div>

      <div className="glass-card p-4 rounded-2xl space-y-2">
        <div className="text-xs uppercase text-on-surface-variant">Estado de VM 100</div>
        <div className="font-mono text-base font-bold">
          {pveStatus ? pveStatus.vm_100_status : 'Consultando pve...'}
        </div>
        {pveStatus?.recent_alerts?.length > 0 && (
          <div className="pt-2 space-y-1">
            <div className="text-xs text-on-surface-variant">Últimos eventos en pve:</div>
            {pveStatus.recent_alerts.slice(0, 5).map((a, idx) => (
              <div key={idx} className="text-xs font-mono bg-surface-container-lowest p-2 rounded">
                {a.summary}
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="glass-card p-4 rounded-2xl space-y-3">
        <label className="block text-xs text-on-surface-variant" htmlFor="bg-totp">
          Código TOTP (obligatorio para qm start / reboot 100)
        </label>
        <input
          id="bg-totp"
          type="text"
          inputMode="numeric"
          maxLength={6}
          value={totpCode}
          onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          placeholder="000000"
          className="w-full px-3 py-2 rounded-lg bg-surface-container border border-outline-variant font-mono tracking-widest"
        />

        {error && <p className="text-xs text-error">{error}</p>}
        {message && <p className="text-xs text-emerald-400">{message}</p>}

        <div className="flex gap-3">
          <button
            type="button"
            disabled={busy}
            onClick={() => triggerVMAction('vm.start')}
            className="flex-1 py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
          >
            Iniciar VM 100
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => triggerVMAction('vm.reboot')}
            className="flex-1 py-2.5 px-4 rounded-xl border border-error/50 text-error font-semibold text-sm disabled:opacity-50"
          >
            Reiniciar VM 100
          </button>
        </div>
      </div>
    </div>
  )
}
