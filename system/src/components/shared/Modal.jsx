import { useEffect } from 'react'

const SIZE_CLASSES = {
  sm: 'max-w-sm',
  md: 'max-w-md',
  lg: 'max-w-2xl',
  xl: 'max-w-4xl',
  '2xl': 'max-w-6xl',
}

export function Modal({ open, onClose, title, children, size = 'md' }) {
  useEffect(() => {
    if (!open) {
      document.body.style.overflow = ''
      return undefined
    }
    document.body.style.overflow = 'hidden'
    const closeOnEscape = (event) => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      event.stopImmediatePropagation()
      onClose?.()
    }
    document.addEventListener('keydown', closeOnEscape, true)
    return () => {
      document.body.style.overflow = ''
      document.removeEventListener('keydown', closeOnEscape, true)
    }
  }, [open, onClose])

  if (!open) return null

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center p-3 sm:p-4">
      <div className="absolute inset-0 bg-black/70" onClick={onClose} />
      <div
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === 'string' ? title : undefined}
        className={`relative flex max-h-[92vh] w-full ${SIZE_CLASSES[size] || SIZE_CLASSES.md} flex-col overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest p-4 shadow-xl sm:p-6`}
      >
        <div className="mb-4 flex shrink-0 items-start justify-between gap-4">
          <h3 className="min-w-0 break-words text-[16px] font-semibold text-on-surface">{title}</h3>
          <button type="button" onClick={onClose} aria-label="Close" className="shrink-0 text-on-surface-variant transition-colors hover:text-on-surface">
            <span className="material-symbols-outlined" style={{ fontSize: 20 }}>close</span>
          </button>
        </div>
        <div className="min-h-0 overflow-y-auto pr-0.5">
          {children}
        </div>
      </div>
    </div>
  )
}
