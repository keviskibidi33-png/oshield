import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'

export function ChatDrawer({ open, onClose }) {
  const { t } = useI18n()
  if (!open) return null

  return (
    <div className="fixed inset-0 z-50 flex justify-end">
      <div className="absolute inset-0 bg-black/50" onClick={onClose} />
      <aside className="relative w-full max-w-[420px] h-full bg-surface-container-lowest border-l border-outline-variant p-4 flex flex-col shadow-2xl">
        <div className="flex items-center justify-between pb-3 mb-3 border-b border-outline-variant">
          <div className="flex items-center gap-2">
            <span className="material-symbols-outlined text-primary">smart_toy</span>
            <h2 className="text-sm font-bold text-on-surface">{t('chat.title')}</h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t('common.close')}
            className="p-1.5 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <div className="flex-1 min-h-0">
          <ChatPanel />
        </div>
      </aside>
    </div>
  )
}
