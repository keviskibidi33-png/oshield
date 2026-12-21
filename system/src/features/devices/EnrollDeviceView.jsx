import { useState } from 'react'
import { Capacitor } from '@capacitor/core'
import { BarcodeScanner } from '@capacitor-mlkit/barcode-scanning'
import { api } from '../../lib/api'
import { ensureDeviceKeyPair, setRegisteredDeviceId } from '../../lib/deviceKey'
import { useI18n } from '../../contexts/I18nContext'

export function EnrollDeviceView() {
  const { t } = useI18n()
  const [enrollToken, setEnrollToken] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [deviceName, setDeviceName] = useState('Android Device')
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function scanQR() {
    setError('')
    try {
      if (!Capacitor.isNativePlatform()) {
        setError('QR scanner requires Android APK; paste enroll_token manually.')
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
    } catch (err) {
      setError(err.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="max-w-md mx-auto p-4 md:p-6 space-y-4">
      <div className="flex items-center gap-3">
        <div className="w-10 h-10 rounded-xl bg-primary/15 border border-primary/30 flex items-center justify-center">
          <span className="material-symbols-outlined text-primary">phonelink_lock</span>
        </div>
        <div>
          <h2 className="text-lg font-bold text-on-surface">{t('enroll.title')}</h2>
          <p className="text-xs text-on-surface-variant">{t('enroll.subtitle')}</p>
        </div>
      </div>

      <button
        type="button"
        onClick={scanQR}
        className="w-full min-h-[44px] py-2.5 px-4 rounded-xl border border-primary/40 text-primary font-semibold text-sm flex items-center justify-center gap-2"
      >
        <span className="material-symbols-outlined text-[18px]">qr_code_scanner</span>
        {t('enroll.scanQr')}
      </button>

      <form onSubmit={handleEnroll} className="tonal-card p-5 rounded-2xl space-y-3">
        <input
          type="text"
          value={deviceName}
          onChange={(e) => setDeviceName(e.target.value)}
          placeholder={t('enroll.deviceName')}
          className="w-full px-3 py-2.5 rounded-lg bg-background border border-outline-variant text-on-surface text-sm"
          required
        />
        <input
          type="text"
          value={enrollToken}
          onChange={(e) => setEnrollToken(e.target.value)}
          placeholder={t('enroll.tokenPlaceholder')}
          className="w-full px-3 py-2.5 rounded-lg bg-background border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        <input
          type="text"
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={6}
          value={totpCode}
          onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          placeholder={t('enroll.totpPlaceholder')}
          className="w-full px-3 py-2.5 rounded-lg bg-background border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        {error && <p className="text-xs text-error">{error}</p>}
        {status && <p className="text-xs text-success">{status}</p>}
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
