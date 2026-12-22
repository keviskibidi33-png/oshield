import { useEffect, useState } from 'react'
import { checkServerHealth, pveContingencyApi } from '../../lib/api'
import { buildSignedApproval } from '../../lib/deviceKey'
import { useI18n } from '../../contexts/I18nContext'

export function ContingencyView({ onRecovered }) {
  const { t } = useI18n()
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
        if (active) {
          const msg = e?.name === 'AbortError' || e?.message === 'Failed to fetch'
            ? t('common.connectionError')
            : (e.message || t('common.connectionError'))
          setError(msg)
        }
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
  }, [onRecovered, t])

  async function retryServer() {
    const ok = await checkServerHealth(3000)
    if (ok && onRecovered) onRecovered()
  }

  async function triggerVMAction(actionId) {
    setError('')
    setMessage('')
    if (totpCode.trim().length !== 6) {
      setError(t('approval.totpRequiredError'))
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
      setMessage(res.output || actionId)
    } catch (e) {
      const msg = e?.name === 'AbortError' || e?.message === 'Failed to fetch'
        ? t('common.connectionError')
        : (e.message || t('common.error'))
      setError(msg)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="min-h-screen bg-background text-on-surface px-4 py-6 pt-[max(1.5rem,env(safe-area-inset-top))] pb-[max(1.5rem,env(safe-area-inset-bottom))] max-w-lg mx-auto space-y-5">
      <div className="p-4 rounded-2xl bg-error-container/30 border border-error/40 flex items-start gap-3">
        <span className="material-symbols-outlined text-error mt-0.5">emergency_home</span>
        <div className="flex-1">
          <h1 className="text-lg font-bold text-error">{t('contingency.title')}</h1>
          <p className="text-xs text-on-surface-variant mt-1">{t('contingency.subtitle')}</p>
          <button
            type="button"
            onClick={retryServer}
            className="mt-2.5 text-xs font-semibold text-primary hover:underline flex items-center gap-1"
          >
            <span className="material-symbols-outlined text-[15px]">refresh</span>
            {t('common.retry')}
          </button>
        </div>
      </div>

      <div className="tonal-card p-4 rounded-2xl space-y-2">
        <div className="flex items-center gap-2 text-xs uppercase text-on-surface-variant font-semibold">
          <span className="material-symbols-outlined text-[16px]">dns</span>
          {t('contingency.vmStatusLabel')}
        </div>
        <div className="font-mono text-base font-bold text-on-surface">
          {pveStatus ? pveStatus.vm_100_status : t('contingency.checking')}
        </div>
        {pveStatus?.recent_alerts?.length > 0 && (
          <div className="pt-2 space-y-1">
            <div className="text-xs text-on-surface-variant">{t('contingency.recentEvents')}</div>
            {pveStatus.recent_alerts.slice(0, 5).map((a, idx) => (
              <div key={idx} className="text-xs font-mono bg-surface-container-low p-2 rounded">
                {a.summary}
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="tonal-card p-4 rounded-2xl space-y-3">
        <label className="block text-xs text-on-surface-variant" htmlFor="bg-totp">
          {t('contingency.totpLabel')}
        </label>
        <input
          id="bg-totp"
          type="text"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          value={totpCode}
          onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          placeholder="000000"
          className="w-full px-3 py-2.5 rounded-lg bg-background border border-outline-variant font-mono text-center text-lg tracking-widest text-on-surface"
        />

        {error && <p className="text-xs text-error">{error}</p>}
        {message && <p className="text-xs text-success">{message}</p>}

        <div className="flex gap-3">
          <button
            type="button"
            disabled={busy}
            onClick={() => triggerVMAction('vm.start')}
            className="flex-1 min-h-[48px] py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
          >
            {t('contingency.startVm')}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => triggerVMAction('vm.reboot')}
            className="flex-1 min-h-[48px] py-2.5 px-4 rounded-xl border border-error/50 text-error font-semibold text-sm disabled:opacity-50"
          >
            {t('contingency.rebootVm')}
          </button>
        </div>
      </div>
    </div>
  )
}
