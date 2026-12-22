import { Capacitor, registerPlugin } from '@capacitor/core'

const OzyDeviceKey = registerPlugin('OzyDeviceKey')

function randomHexNonce(bytes = 16) {
  const buf = new Uint8Array(bytes)
  crypto.getRandomValues(buf)
  return Array.from(buf, (b) => b.toString(16).padStart(2, '0')).join('')
}

export function getRegisteredDeviceId() {
  return localStorage.getItem('ozyshield_device_id') || ''
}

export function setRegisteredDeviceId(id) {
  if (id) localStorage.setItem('ozyshield_device_id', id)
}

export function clearRegisteredDevice() {
  localStorage.removeItem('ozyshield_device_id')
  localStorage.removeItem('ozyshield_web_pub_pem')
  localStorage.removeItem('ozyshield_web_priv_b64')
}

export async function ensureDeviceKeyPair() {
  if (Capacitor.isNativePlatform()) {
    const res = await OzyDeviceKey.ensureKeyPair()
    return res.publicKeyPem
  }
  // Web fallback (non-hardware, for desktop browser testing only)
  const storedPub = localStorage.getItem('ozyshield_web_pub_pem')
  if (storedPub) return storedPub

  const kp = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, ['sign', 'verify'])
  const spki = await crypto.subtle.exportKey('spki', kp.publicKey)
  const pkcs8 = await crypto.subtle.exportKey('pkcs8', kp.privateKey)
  const pubB64 = btoa(String.fromCharCode(...new Uint8Array(spki)))
  const privB64 = btoa(String.fromCharCode(...new Uint8Array(pkcs8)))
  const pem = `-----BEGIN PUBLIC KEY-----\n${pubB64.match(/.{1,64}/g).join('\n')}\n-----END PUBLIC KEY-----\n`
  localStorage.setItem('ozyshield_web_pub_pem', pem)
  localStorage.setItem('ozyshield_web_priv_b64', privB64)
  return pem
}

export async function signPayloadWithBiometrics(payloadStr) {
  if (Capacitor.isNativePlatform()) {
    const res = await OzyDeviceKey.signPayload({ payload: payloadStr })
    return { payload_b64: res.payloadB64, sig_b64: res.sigB64 }
  }
  const privB64 = localStorage.getItem('ozyshield_web_priv_b64')
  if (!privB64) throw new Error('DEVICE_KEY_MISSING')
  const privBytes = Uint8Array.from(atob(privB64), (c) => c.charCodeAt(0))
  const privKey = await crypto.subtle.importKey('pkcs8', privBytes, { name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign'])
  const rawBytes = new TextEncoder().encode(payloadStr)
  const ieeeSig = await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, privKey, rawBytes)
  const derSig = ieee1363ToDer(new Uint8Array(ieeeSig))
  return {
    payload_b64: btoa(unescape(encodeURIComponent(payloadStr))),
    sig_b64: btoa(String.fromCharCode(...derSig)),
  }
}

export async function buildSignedApproval({ incidentId, nodeId, actionId, params, deviceId }) {
  const devId = deviceId || getRegisteredDeviceId()
  if (!devId) throw new Error('DEVICE_NOT_ENROLLED')

  const now = new Date()
  const expires = new Date(now.getTime() + 15 * 60 * 1000)
  const envelope = {
    v: 1,
    approval_id: `apr_${randomHexNonce(8)}`,
    incident_id: incidentId,
    node_id: nodeId,
    action_id: actionId,
    params: params || {},
    nonce: randomHexNonce(16),
    issued_at: now.toISOString(),
    expires_at: expires.toISOString(),
    device_id: devId,
  }
  return signPayloadWithBiometrics(JSON.stringify(envelope))
}

function ieee1363ToDer(sig) {
  const r = trimAndPadInt(sig.slice(0, 32))
  const s = trimAndPadInt(sig.slice(32, 64))
  const totalLen = 2 + r.length + 2 + s.length
  const out = new Uint8Array(2 + totalLen)
  out[0] = 0x30
  out[1] = totalLen
  out[2] = 0x02
  out[3] = r.length
  out.set(r, 4)
  out[4 + r.length] = 0x02
  out[5 + r.length] = s.length
  out.set(s, 6 + r.length)
  return out
}

function trimAndPadInt(bytes) {
  let i = 0
  while (i < bytes.length - 1 && bytes[i] === 0) i++
  const trimmed = bytes.slice(i)
  if (trimmed[0] & 0x80) {
    const padded = new Uint8Array(trimmed.length + 1)
    padded[0] = 0
    padded.set(trimmed, 1)
    return padded
  }
  return trimmed
}
