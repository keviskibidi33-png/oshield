import { useEffect } from 'react'
import { useI18n } from '../../contexts/I18nContext'

export function Toast({ message, tone = 'success', onClose, duration = 4200 }) {
  const { t } = useI18n()
  useEffect(() => {
    if (!message) return undefined
    const timer = setTimeout(() => onClose?.(), duration)
    return () => clearTimeout(timer)
  }, [message, duration, onClose])

  if (!message) return null
  const palette = tone === 'error'
    ? 'border-error/45 bg-error-container text-on-error-container'
    : tone === 'info'
      ? 'border-primary/40 bg-surface-container-high text-on-surface'
      : 'border-success/40 bg-success-container text-on-success-container'
  const icon = tone === 'error' ? 'error' : tone === 'info' ? 'info' : 'check_circle'

  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      aria-live={tone === 'error' ? 'assertive' : 'polite'}
      className={`chat-toast fixed bottom-5 right-4 z-[130] flex max-w-[min(25rem,calc(100vw-2rem))] items-start gap-2.5 rounded-2xl border px-4 py-3 text-xs font-medium shadow-2xl ${palette}`}
    >
      <span className="material-symbols-outlined mt-0.5 shrink-0 text-[18px]" aria-hidden="true">{icon}</span>
      <span className="min-w-0 flex-1 leading-5 break-words">{message}</span>
      <button
        type="button"
        onClick={() => onClose?.()}
        aria-label={t('common.close')}
        className="grid h-7 w-7 shrink-0 place-items-center rounded-lg hover:bg-black/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-current/40"
      >
        <span className="material-symbols-outlined text-[16px]" aria-hidden="true">close</span>
      </button>
    </div>
  )
}
