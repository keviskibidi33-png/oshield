import { useEffect, useRef, useState } from 'react'
import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../../components/shared/AIIcon'

export function ChatDrawer({ open, onClose, incidentContext = null }) {
  const { t } = useI18n()
  const panelRef = useRef(null)
  const closeButtonRef = useRef(null)
  const [isMobile, setIsMobile] = useState(() => typeof window !== 'undefined' && window.innerWidth < 768)

  useEffect(() => {
    const updateViewport = () => setIsMobile(window.innerWidth < 768)
    window.addEventListener('resize', updateViewport)
    return () => window.removeEventListener('resize', updateViewport)
  }, [])

  useEffect(() => {
    if (!open) return undefined
    const previouslyFocused = document.activeElement
    if (isMobile) document.body.classList.add('chat-drawer-open')
    if (isMobile) closeButtonRef.current?.focus()

    function onKeyDown(event) {
      if (event.key === 'Escape') {
        if (panelRef.current?.querySelector('[data-chat-approval-open="true"]')) return
        event.preventDefault()
        onClose?.()
        return
      }
      if (!isMobile || event.key !== 'Tab' || !panelRef.current) return
      const focusable = Array.from(panelRef.current.querySelectorAll(
        'a[href], summary, button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
      )).filter((element) => element.tagName === 'SUMMARY' || !element.closest('details:not([open])'))
      if (focusable.length === 0) {
        event.preventDefault()
        panelRef.current.focus()
        return
      }
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (event.shiftKey && (document.activeElement === first || document.activeElement === panelRef.current)) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }

    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.body.classList.remove('chat-drawer-open')
      if (previouslyFocused instanceof HTMLElement && previouslyFocused.isConnected) previouslyFocused.focus()
    }
  }, [open, isMobile, onClose])

  if (!open) return null

  return (
    <div className="fixed inset-0 z-[70] flex md:relative md:inset-auto md:z-auto md:block md:w-[380px] md:flex-shrink-0 lg:w-[430px]">
      <button
        type="button"
        aria-label={t('common.close')}
        tabIndex={-1}
        onClick={onClose}
        className="absolute inset-0 z-0 cursor-default bg-[#142626]/45 backdrop-blur-[2px] md:hidden"
      />
      <aside
        ref={panelRef}
        role="dialog"
        aria-modal={isMobile ? 'true' : undefined}
        aria-label={t('chat.title')}
        tabIndex={-1}
        className="relative z-10 flex h-[100dvh] w-full flex-col overflow-hidden border-l border-outline-variant/80 bg-surface-container-lowest shadow-2xl md:sticky md:top-16 md:h-[calc(100dvh-4rem)] md:w-[380px] md:shadow-none lg:w-[430px]"
      >
        <div className="flex items-center justify-between gap-4 border-b border-outline-variant/75 px-4 pb-3 pt-[max(env(safe-area-inset-top),.75rem)] md:px-5 md:pt-4">
          <div className="flex min-w-0 items-center gap-3">
            <span className="grid h-9 w-9 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary">
              <AIIcon size={19} />
            </span>
            <div className="min-w-0">
              <h2 id="chat-drawer-title" className="truncate text-sm font-bold text-on-surface">{t('chat.title')}</h2>
              <p className="text-[11px] text-on-surface-variant">{t('chat.subtitle')}</p>
            </div>
          </div>
          <button
            ref={closeButtonRef}
            type="button"
            onClick={onClose}
            aria-label={t('common.close')}
            className="grid min-h-10 min-w-10 shrink-0 place-items-center rounded-xl text-on-surface-variant hover:bg-surface-container hover:text-on-surface focus-visible:ring-2 focus-visible:ring-primary/50"
          >
            <span className="material-symbols-outlined text-[20px]" aria-hidden="true">close</span>
          </button>
        </div>
        <div className="min-h-0 flex-1 px-4 pb-[max(env(safe-area-inset-bottom),.75rem)] pt-2 md:px-5">
          <ChatPanel incidentContext={incidentContext} />
        </div>
      </aside>
    </div>
  )
}
