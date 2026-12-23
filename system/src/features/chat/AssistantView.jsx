import { useLocation } from 'react-router-dom'
import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../../components/shared/AIIcon'

export function AssistantView() {
  const { t } = useI18n()
  const location = useLocation()
  const incidentContext = location.state?.incidentContext || null
  return (
    <div className="assistant-shell mx-auto flex h-[calc(100dvh-7.5rem)] w-full max-w-[960px] flex-col px-4 pb-3 pt-4 sm:pt-6 md:h-[calc(100dvh-4rem)] md:px-8 md:pb-5">
      <div className="mb-3 flex shrink-0 items-center gap-3">
        <div className="w-9 h-9 rounded-xl bg-primary/15 flex items-center justify-center">
          <AIIcon size={20} className="text-primary" />
        </div>
        <div>
          <h1 className="text-lg md:text-xl font-bold text-on-surface">{t('chat.title')}</h1>
          <p className="text-xs text-on-surface-variant">{t('chat.subtitle')}</p>
        </div>
      </div>
      <div className="flex-1 min-h-0 border-y border-outline-variant/80 py-3">
        <ChatPanel incidentContext={incidentContext} />
      </div>
    </div>
  )
}
