import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../../components/shared/AIIcon'

export function ChatDrawer({ open, onClose, incidentContext = null }) {
  const { t } = useI18n()
  if (!open) return null

  return (
    <aside
      aria-label={t('chat.title')}
      className="hidden md:flex w-[380px] lg:w-[430px] flex-shrink-0 border-l border-outline-variant bg-surface-container-lowest h-[calc(100vh-4rem)] sticky top-16 p-4 flex-col"
    >
      <div className="flex items-center justify-between pb-3 mb-3 border-b border-outline-variant">
        <div className="flex items-center gap-2">
          <AIIcon size={20} className="text-primary" />
          <h2 className="text-sm font-bold text-on-surface">{t('chat.title')}</h2>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label={t('common.close')}
          className="p-1.5 rounded-lg text-on-surface-variant hover:text-on-surface hover:bg-surface-container"
        >
          <span className="material-symbols-outlined text-[18px]">close</span>
        </button>
      </div>
      <div className="flex-1 min-h-0">
        <ChatPanel incidentContext={incidentContext} />
      </div>
    </aside>
  )
}
