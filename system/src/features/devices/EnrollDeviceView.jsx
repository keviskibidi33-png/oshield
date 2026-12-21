import { useState } from 'react'
import { Capacitor } from '@capacitor/core'
import { BarcodeScanner } from '@capacitor-mlkit/barcode-scanning'
import { api } from '../../lib/api'
import { ensureDeviceKeyPair, setRegisteredDeviceId } from '../../lib/deviceKey'

export function EnrollDeviceView() {
  const [enrollToken, setEnrollToken] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [deviceName, setDeviceName] = useState('Pixel Owner')
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function scanQR() {
    setError('')
    try {
      if (!Capacitor.isNativePlatform()) {
        setError('Escaneo QR disponible en la APK Android; ingresa el token manualmente en navegador.')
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
      setError(e.message || 'Error al escanear QR')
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
      setStatus(`Dispositivo registrado: ${dev.id} (fingerprint ${dev.fingerprint})`)
    } catch (err) {
      setError(err.message || 'No se pudo registrar el dispositivo')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="max-w-md mx-auto p-6 space-y-4">
      <h2 className="text-xl font-bold text-on-surface">Registrar Dispositivo de Aprobación</h2>
      <p className="text-xs text-on-surface-variant">
        Genera un token QR en el panel web, escanéalo aquí y confirma con tu TOTP. La llave privada ECDSA P-256 nunca sale del hardware del teléfono.
      </p>

      <button
        type="button"
        onClick={scanQR}
        className="w-full py-2.5 px-4 rounded-xl border border-primary/40 text-primary font-semibold text-sm"
      >
        Escanear código QR
      </button>

      <form onSubmit={handleEnroll} className="space-y-3">
        <input
          type="text"
          value={deviceName}
          onChange={(e) => setDeviceName(e.target.value)}
          placeholder="Nombre del teléfono"
          className="w-full px-3 py-2 rounded-lg bg-surface-container border border-outline-variant text-on-surface text-sm"
          required
        />
        <input
          type="text"
          value={enrollToken}
          onChange={(e) => setEnrollToken(e.target.value)}
          placeholder="Token de registro (un solo uso)"
          className="w-full px-3 py-2 rounded-lg bg-surface-container border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        <input
          type="text"
          inputMode="numeric"
          maxLength={6}
          value={totpCode}
          onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
          placeholder="Código TOTP (6 dígitos)"
          className="w-full px-3 py-2 rounded-lg bg-surface-container border border-outline-variant text-on-surface font-mono text-sm"
          required
        />
        {error && <p className="text-xs text-error">{error}</p>}
        {status && <p className="text-xs text-emerald-400">{status}</p>}
        <button
          type="submit"
          disabled={busy}
          className="w-full py-2.5 px-4 rounded-xl bg-primary text-on-primary font-semibold text-sm disabled:opacity-50"
        >
          {busy ? 'Registrando...' : 'Vincular Dispositivo'}
        </button>
      </form>
    </div>
  )
}
