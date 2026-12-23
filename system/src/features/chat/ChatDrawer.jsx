import { useEffect, useRef, useState } from 'react'
import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../../components/shared/AIIcon'

const CHAT_WIDTH_STORAGE_KEY = 'ozyshield_chat_width'
const MIN_CHAT_WIDTH = 380
const MAX_CHAT_WIDTH = 960
const DEFAULT_CHAT_WIDTH = 660

function clampChatWidth(value) {
  const viewport = typeof window !== 'undefined' ? window.innerWidth : 1440
  const max = Math.max(MIN_CHAT_WIDTH, Math.min(MAX_CHAT_WIDTH, viewport - 260))
  const parsed = Number(value)
  if (!Number.isFinite(parsed) || parsed <= 0) {
    return Math.min(DEFAULT_CHAT_WIDTH, max)
  }
  return Math.min(Math.max(MIN_CHAT_WIDTH, parsed), max)
}

function storedChatWidth() {
  if (typeof window === 'undefined') return DEFAULT_CHAT_WIDTH
  try {
    return clampChatWidth(localStorage.getItem(CHAT_WIDTH_STORAGE_KEY))
  } catch {
    return DEFAULT_CHAT_WIDTH
  }
}

export function ChatDrawer({ open, onClose, incidentContext = null }) {
  const { t } = useI18n()
  const panelRef = useRef(null)
  const closeButtonRef = useRef(null)
  const dragRef = useRef(null)
  const [chatWidth, setChatWidth] = useState(storedChatWidth)
  const [isMobile, setIsMobile] = useState(() => typeof window !== 'undefined' && window.innerWidth < 768)

  useEffect(() => {
    const updateViewport = () => {
      setIsMobile(window.innerWidth < 768)
      setChatWidth((current) => clampChatWidth(current))
    }
    window.addEventListener('resize', updateViewport)
    return () => window.removeEventListener('resize', updateViewport)
  }, [])

  useEffect(() => {
    try {
      localStorage.setItem(CHAT_WIDTH_STORAGE_KEY, String(Math.round(chatWidth)))
    } catch {
      // ignore storage failures
    }
  }, [chatWidth])

  function handleResizePointerDown(event) {
    if (isMobile) return
    event.preventDefault()
    dragRef.current = { startX: event.clientX, startWidth: chatWidth }
    event.currentTarget.setPointerCapture?.(event.pointerId)
  }

  function handleResizePointerMove(event) {
    if (!dragRef.current) return
    const next = dragRef.current.startWidth + (dragRef.current.startX - event.clientX)
    setChatWidth(clampChatWidth(next))
  }

  function handleResizePointerEnd(event) {
    if (!dragRef.current) return
    dragRef.current = null
    try {
      event.currentTarget.releasePointerCapture?.(event.pointerId)
    } catch {
      // ignore capture release failures
    }
  }

  function handleResizeKeyDown(event) {
    if (event.key === 'Home') {
      event.preventDefault()
      setChatWidth(clampChatWidth(DEFAULT_CHAT_WIDTH))
      return
    }
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
    event.preventDefault()
    const delta = event.key === 'ArrowLeft' ? 32 : -32
    setChatWidth((current) => clampChatWidth(current + delta))
  }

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

  const maxWidth = typeof window !== 'undefined'
    ? Math.max(MIN_CHAT_WIDTH, Math.min(MAX_CHAT_WIDTH, window.innerWidth - 260))
    : MAX_CHAT_WIDTH

  return (
    <div
      className="fixed inset-0 z-[70] flex md:relative md:inset-auto md:z-auto md:block md:shrink-0"
      style={!isMobile ? { width: `${chatWidth}px` } : undefined}
    >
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
        className="relative z-10 flex h-[100dvh] w-full flex-col overflow-hidden border-l border-outline-variant/80 bg-surface-container-lowest shadow-2xl md:sticky md:top-16 md:h-[calc(100dvh-4rem)] md:w-full md:shadow-none"
      >
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label={t('chat.resizeHandle')}
          aria-valuenow={Math.round(chatWidth)}
          aria-valuemin={MIN_CHAT_WIDTH}
          aria-valuemax={Math.round(maxWidth)}
          tabIndex={0}
          title={t('chat.resizeHandle')}
          onPointerDown={handleResizePointerDown}
          onPointerMove={handleResizePointerMove}
          onPointerUp={handleResizePointerEnd}
          onPointerCancel={handleResizePointerEnd}
          onKeyDown={handleResizeKeyDown}
          className="group absolute -left-[3px] inset-y-0 z-30 hidden w-[7px] cursor-col-resize touch-none items-center justify-center md:flex focus-visible:outline-none"
        >
          <span className="h-12 w-1 rounded-full bg-outline-variant/80 transition-colors group-hover:bg-primary group-focus-visible:bg-primary" />
        </div>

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
            title={t('chat.collapse')}
            className="grid min-h-10 min-w-10 shrink-0 place-items-center rounded-xl text-on-surface-variant hover:bg-surface-container hover:text-on-surface focus-visible:ring-2 focus-visible:ring-primary/50"
          >
            <span className="material-symbols-outlined text-[20px]" aria-hidden="true">keyboard_double_arrow_right</span>
          </button>
        </div>
        <div className="min-h-0 flex-1 px-4 pb-[max(env(safe-area-inset-bottom),.75rem)] pt-2 md:px-5">
          <ChatPanel incidentContext={incidentContext} />
        </div>
      </aside>
    </div>
  )
}
