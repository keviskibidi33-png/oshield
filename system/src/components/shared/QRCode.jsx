import { useMemo } from 'react'
import qrcode from 'qrcode-generator'

export function QRCode({ value, size = 180, className = '', label = '' }) {
  const svg = useMemo(() => {
    if (!value) return ''
    try {
      const qr = qrcode(0, 'M')
      qr.addData(value)
      qr.make()
      return qr.createSvgTag({ cellSize: 4, margin: 2, scalable: true })
    } catch {
      return ''
    }
  }, [value])

  if (!svg) return null

  return (
    <div
      className={`inline-flex items-center justify-center bg-white p-2.5 rounded-xl border border-outline-variant ${className}`}
      style={{ width: size, height: size }}
      role="img"
      aria-label={label}
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  )
}
