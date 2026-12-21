import { useLocation } from 'react-router-dom'
import { ChatPanel } from './ChatPanel'
import { useI18n } from '../../contexts/I18nContext'
import { AIIcon } from '../../components/shared/AIIcon'

export function AssistantView() {
  const { t } = useI18n()
  const location = useLocation()
  const incidentContext = location.state?.incidentContext || null
  return (
    <div className="max-w-[900px] mx-auto px-4 md:px-8 pt-6 pb-4 h-[calc(100vh-7.5rem)] md:h-[calc(100vh-4.5rem)] flex flex-col">
      <div className="mb-3 flex items-center gap-2.5">
        <div className="w-9 h-9 rounded-xl bg-primary/15 flex items-center justify-center">
          <AIIcon size={20} className="text-primary" />
        </div>
        <div>
          <h1 className="text-lg md:text-xl font-bold text-on-surface">{t('chat.title')}</h1>
          <p className="text-xs text-on-surface-variant">{t('chat.subtitle')}</p>
        </div>
      </div>
      <div className="flex-1 min-h-0 tonal-card rounded-2xl p-4">
        <ChatPanel incidentContext={incidentContext} />
      </div>
    </div>
  )
}
