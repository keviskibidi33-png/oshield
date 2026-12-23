import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Capacitor } from '@capacitor/core'
import { BarcodeScanner } from '@capacitor-mlkit/barcode-scanning'
import { api } from '../../lib/api'
import { copyToClipboard } from '../../lib/clipboard'
import { ensureDeviceKeyPair, setRegisteredDeviceId } from '../../lib/deviceKey'
import { useAuth } from '../../contexts/AuthContext'
import { useI18n } from '../../contexts/I18nContext'
import { QRCode } from '../../components/shared/QRCode'

export function EnrollDeviceView() {
  const { t, formatDateTime } = useI18n()
  const { isOwner, user } = useAuth()
  const navigate = useNavigate()
  const [enrollToken, setEnrollToken] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [deviceName, setDeviceName] = useState(() => t('enroll.defaultDeviceName'))
  const [enrollInfo, setEnrollInfo] = useState(null)
  const [tokenBusy, setTokenBusy] = useState(false)
  const [copied, setCopied] = useState(false)
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function generateToken() {
    setError('')
    setStatus('')
    setCopied(false)
    setTokenBusy(true)
    try {
      const res = await api.post('/devices/enroll/start', {})
      setEnrollInfo(res)
      if (res?.enroll_token) setEnrollToken(res.enroll_token)
    } catch (e) {
      setError(e.message || t('enroll.tokenError'))
    } finally {
      setTokenBusy(false)
    }
  }

  async function copyToken() {
    const token = enrollInfo?.enroll_token || enrollToken
    const ok = await copyToClipboard(token)
    if (ok) {
      setCopied(true)
      setError('')
      setTimeout(() => setCopied(false), 2000)
    } else {
      setError(t('common.copyError'))
    }
  }

  async function scanQR() {
    setError('')
    try {
      if (!Capacitor.isNativePlatform()) {
        setError(t('enroll.webScannerUnavailable'))
        return
      }
      const { barcodes } = await BarcodeScanner.scan()
      if (barcodes?.length > 0) {
        const raw = barcodes[0].rawValue || ''
        try {
          const parsed = JSON.parse(raw)
          setEnrollToken(parsed.enroll_token || raw)
        } catch {
          setEnrollToken(raw)
        }
      }
    } catch (e) {
      setError(e.message || t('common.error'))
    }
  }

  async function handleEnroll(e) {
    e.preventDefault()
    setError('')
    setStatus('')
    setBusy(true)
    try {
      const publicKeyPem = await ensureDeviceKeyPair()
      const dev = await api.post('/devices/enroll/complete', {
        enroll_token: enrollToken.trim(),
        totp_code: totpCode.trim(),
        device_name: deviceName.trim(),
        public_key_pem: publicKeyPem,
      })
      setRegisteredDeviceId(dev.id)
      setStatus(t('enroll.success', { id: dev.id, fp: dev.fingerprint }))
      setEnrollInfo(null)
      setEnrollToken('')
      setTotpCode('')
    } catch (err) {
      setError(err.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  if (!isOwner) {
    return (
      <div className="max-w-md mx-auto p-4 md:p-6">
        <div className="tonal-card p-5 rounded-2xl text-sm text-on-surface-variant">{t('enroll.ownerOnly')}</div>
      </div>
    )
  }

  const qrValue = enrollInfo?.enroll_token ? JSON.stringify({ enroll_token: enrollInfo.enroll_token }) : ''

  return (
    <div className="enroll-view max-w-xl mx-auto p-4 md:p-6 space-y-4">
      <div className="flex items-center gap-3">
        <div className="w-10 h-10 rounded-xl bg-primary/10 flex items-center justify-center">
          <span className="material-symbols-outlined text-primary">phonelink_lock</span>
        </div>
        <div>
          <h2 className="text-lg font-bold text-on-surface">{t('enroll.title')}</h2>
          <p className="text-xs text-on-surface-variant">{t('enroll.subtitle')}</p>
        </div>
      </div>

      {!user?.totp_enabled && (
        <div role="status" className="border-y border-tertiary/35 bg-tertiary-container/15 px-3 py-4 flex flex-col sm:flex-row sm:items-center gap-3">
          <div className="flex items-center gap-2 text-xs text-on-surface flex-1">
            <span className="material-symbols-outlined text-tertiary text-[20px]">shield</span>
            <span>{t('enroll.totpRequiredHint')}</span>
          </div>
          <button
            type="button"
            onClick={() => navigate('/settings')}
            className="min-h-[40px] px-3.5 py-2 rounded-xl border border-tertiary/50 text-tertiary text-xs font-semibold hover:bg-tertiary/10"
          >
            {t('enroll.goToSettings')}
          </button>
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <button
          type="button"
          onClick={generateToken}
          disabled={tokenBusy}
          className="min-h-[44px] py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm flex items-center justify-center gap-2 disabled:opacity-50"
        >
          <span className={`material-symbols-outlined text-[18px] ${tokenBusy ? 'animate-spin' : ''}`}>
            {tokenBusy ? 'progress_activity' : 'key'}
          </span>
          {tokenBusy ? t('enroll.generating') : t('enroll.generateToken')}
        </button>
        <button
          type="button"
          onClick={scanQR}
          className="min-h-[44px] py-2.5 px-4 rounded-xl border border-primary/40 text-primary font-semibold text-sm flex items-center justify-center gap-2"
        >
          <span className="material-symbols-outlined text-[18px]">qr_code_scanner</span>
          {t('enroll.scanQr')}
        </button>
      </div>

      {enrollInfo?.enroll_token && (
        <section className="tonal-card p-4 md:p-5 rounded-2xl space-y-4">
          <div className="text-xs font-semibold uppercase text-primary">{t('enroll.tokenLabel')}</div>
          <div className="flex flex-col sm:flex-row items-center gap-4">
            <QRCode value={qrValue} size={180} label={t('enroll.qrLabel')} />
            <div className="flex-1 min-w-0 space-y-3 w-full">
              <p className="text-xs text-on-surface-variant">{t('enroll.qrHint')}</p>
              <code className="block p-3 rounded-xl bg-surface-container-low border border-outline-variant font-mono text-xs text-on-surface break-all">
                {enrollInfo.enroll_token}
              </code>
              {enrollInfo.expires_at && (
                <p className="text-[11px] text-on-surface-variant">
                  {t('enroll.tokenGenerated', { time: formatDateTime(enrollInfo.expires_at) })}
                </p>
              )}
              <button
                type="button"
                onClick={copyToken}
                className="min-h-[42px] px-3.5 py-2 rounded-xl bg-surface-container-low border border-outline-variant text-on-surface text-xs font-semibold flex items-center gap-2 hover:bg-surface-container"
              >
                <span className="material-symbols-outlined text-[17px]">content_copy</span>
                {copied ? t('common.copied') : t('enroll.copyToken')}
              </button>
            </div>
          </div>
        </section>
      )}

      <form onSubmit={handleEnroll} className="space-y-3 border-t border-outline-variant/80 py-5">
        <input
          type="text"
          value={deviceName}
          onChange={(e) => setDeviceName(e.target.value)}
          aria-label={t('enroll.deviceName')}
          placeholder={t('enroll.deviceName')}
          className="min-h-[46px] w-full px-3.5 py-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant text-on-surface text-sm"
          required
        />
        <input
          type="text"
          value={enrollToken}
          onChange={(e) => setEnrollToken(e.target.value)}
          aria-label={t('enroll.tokenPlaceholder')}
          placeholder={t('enroll.tokenPlaceholder')}
          className="min-h-[46px] w-full px-3.5 py-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        <input
          type="text"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          value={totpCode}
          onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          aria-label={t('enroll.totpPlaceholder')}
          placeholder={t('enroll.totpPlaceholder')}
          className="min-h-[46px] w-full px-3.5 py-2.5 rounded-xl bg-surface-container-lowest border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        {error && <p role="alert" className="text-xs text-error">{error}</p>}
        {status && <p role="status" aria-live="polite" className="text-xs text-success">{status}</p>}
        <button
          type="submit"
          disabled={busy}
          className="w-full min-h-[48px] py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
        >
          {busy ? t('enroll.submitting') : t('enroll.submit')}
        </button>
      </form>
    </div>
  )
}
