import { useI18n } from '../../contexts/I18nContext'

const STATUS_META = {
  approved: {
    labelKey: 'chat.agentStatusQueued',
    icon: 'schedule',
    box: 'bg-tertiary-container/20 border-tertiary/30',
    badge: 'bg-tertiary-container/40 text-tertiary',
    iconClass: 'text-tertiary',
  },
  executing: {
    labelKey: 'chat.agentStatusExecuting',
    icon: 'progress_activity',
    box: 'bg-primary/10 border-primary/30',
    badge: 'bg-primary/15 text-primary',
    iconClass: 'text-primary animate-spin',
  },
  completed: {
    labelKey: 'chat.agentStatusCompleted',
    icon: 'task_alt',
    box: 'bg-success-container/20 border-success/30',
    badge: 'bg-success-container/40 text-success',
    iconClass: 'text-success',
  },
  failed: {
    labelKey: 'chat.agentStatusFailed',
    icon: 'error',
    box: 'bg-error-container/20 border-error/30',
    badge: 'bg-error-container/40 text-error',
    iconClass: 'text-error',
  },
  cancelled: {
    labelKey: 'chat.agentStatusCancelled',
    icon: 'block',
    box: 'bg-surface-container-low border-outline-variant',
    badge: 'bg-surface-container text-on-surface-variant',
    iconClass: 'text-on-surface-variant',
  },
}

function stepIcon(state) {
  if (state === 'done') return 'check_circle'
  if (state === 'active') return 'progress_activity'
  if (state === 'error') return 'error'
  return 'radio_button_unchecked'
}

function stepClass(state) {
  if (state === 'done') return 'text-success'
  if (state === 'active') return 'text-primary'
  if (state === 'error') return 'text-error'
  return 'text-on-surface-variant/45'
}

export function AgentActivityCard({ action, cancelling = false, onCancel }) {
  const { t, formatDateTime } = useI18n()
  const status = action.status || 'approved'
  const meta = STATUS_META[status] || STATUS_META.approved
  const isActive = status === 'approved' || status === 'executing'
  const isDone = status === 'completed'
  const isFailed = status === 'failed'
  const failedAtVerify = isFailed && action.exit_code === 0
  const modeLabel = action.node_mode === 'dry_run'
    ? t('chat.agentModeDryRun')
    : action.node_mode === 'enforce'
      ? t('chat.agentModeEnforce')
      : (action.node_mode || '—')
  const params = action.params || {}
  const paramKeys = Object.keys(params)

  const steps = [
    {
      key: 'signed',
      label: t('chat.agentStepSigned'),
      state: 'done',
    },
    {
      key: 'pickup',
      label: t('chat.agentStepPickup'),
      state: status === 'approved' ? 'active' : (status === 'cancelled' ? 'pending' : 'done'),
    },
    {
      key: 'execute',
      label: t('chat.agentStepExecute'),
      state: status === 'executing'
        ? 'active'
        : (isDone ? 'done' : (isFailed ? (failedAtVerify ? 'done' : 'error') : 'pending')),
    },
    {
      key: 'verify',
      label: t('chat.agentStepVerify'),
      state: isDone ? 'done' : (isFailed ? (failedAtVerify ? 'error' : 'pending') : 'pending'),
    },
  ]

  return (
    <div className={`rounded-2xl border p-3.5 space-y-3 ${meta.box}`}>
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-9 h-9 rounded-xl bg-surface-container-lowest/80 border border-outline-variant flex items-center justify-center flex-shrink-0">
            <span className={`material-symbols-outlined text-[20px] ${meta.iconClass}`}>{meta.icon}</span>
          </div>
          <div className="min-w-0">
            <div className="text-[10px] font-semibold uppercase tracking-wider text-on-surface-variant">
              {t('chat.agentActionLabel')}
            </div>
            <div className="font-mono text-xs md:text-sm font-bold text-on-surface break-all">
              {action.action_id}
            </div>
            <div className="text-[11px] text-on-surface-variant mt-0.5 truncate">
              {action.node_id} · {modeLabel}
            </div>
          </div>
        </div>
        <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold flex-shrink-0 ${meta.badge}`}>
          <span className={`material-symbols-outlined text-[13px] ${status === 'executing' ? 'animate-spin' : ''}`}>{meta.icon}</span>
          {t(meta.labelKey)}
        </span>
      </div>

      <div className="grid grid-cols-2 gap-2 text-[11px]">
        <div className="p-2 rounded-xl bg-surface-container-lowest/70 border border-outline-variant/60 min-w-0">
          <div className="text-on-surface-variant">{t('chat.agentIncidentLabel')}</div>
          <div className="font-mono text-on-surface truncate mt-0.5">{action.incident_id || '—'}</div>
        </div>
        <div className="p-2 rounded-xl bg-surface-container-lowest/70 border border-outline-variant/60 min-w-0">
          <div className="text-on-surface-variant">{t('nodes.mode')}</div>
          <div className="font-mono text-on-surface truncate mt-0.5">{modeLabel}</div>
        </div>
      </div>

      {paramKeys.length > 0 && (
        <div className="space-y-1">
          <div className="text-[10px] font-semibold uppercase text-on-surface-variant">{t('chat.agentParams')}</div>
          <pre className="p-2 rounded-xl bg-surface-container-lowest/80 border border-outline-variant font-mono text-[10px] text-on-surface overflow-x-auto">
            {JSON.stringify(params, null, 2)}
          </pre>
        </div>
      )}

      <ol className="space-y-1.5">
        {steps.map((step) => (
          <li key={step.key} className="flex items-center gap-2 text-[11px]">
            <span className={`material-symbols-outlined text-[16px] flex-shrink-0 ${stepClass(step.state)} ${step.state === 'active' ? 'animate-spin' : ''}`}>
              {stepIcon(step.state)}
            </span>
            <span className={step.state === 'pending' ? 'text-on-surface-variant/60' : 'text-on-surface'}>
              {step.label}
            </span>
          </li>
        ))}
      </ol>

      {status === 'approved' && (
        <div className="flex items-center gap-2 text-[11px] text-tertiary bg-surface-container-lowest/70 border border-tertiary/20 rounded-xl px-2.5 py-2">
          <span className="material-symbols-outlined text-[15px] animate-pulse">hourglass_top</span>
          {t('chat.agentWaitingAgent')}
        </div>
      )}

      {status === 'executing' && (
        <div className="flex items-center gap-2 text-[11px] text-primary bg-surface-container-lowest/70 border border-primary/20 rounded-xl px-2.5 py-2">
          <span className="material-symbols-outlined text-[15px] animate-spin">progress_activity</span>
          {t('chat.agentExecutingDetail')}
        </div>
      )}

      {action.node_mode === 'dry_run' && isActive && (
        <p className="text-[10px] text-on-surface-variant flex items-start gap-1.5">
          <span className="material-symbols-outlined text-[14px] text-tertiary">science</span>
          {t('chat.agentDryRunNote')}
        </p>
      )}

      {action.output && (
        <div className="space-y-1">
          <div className="text-[10px] font-semibold uppercase text-on-surface-variant">{t('chat.agentOutput')}</div>
          <pre className="p-2 rounded-xl bg-surface-container-lowest/80 border border-outline-variant font-mono text-[10px] text-on-surface max-h-40 overflow-auto whitespace-pre-wrap break-words">
            {action.output}
          </pre>
          {action.exit_code !== undefined && action.exit_code !== null && (
            <span className={`inline-block text-[10px] font-mono px-2 py-0.5 rounded-full ${action.exit_code === 0 ? 'bg-success-container/40 text-success' : 'bg-error-container/40 text-error'}`}>
              {t('chat.agentExitCode', { code: action.exit_code })}
            </span>
          )}
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1 border-t border-outline-variant/50">
        <div className="text-[10px] text-on-surface-variant space-y-0.5">
          {action.created_at && (
            <div>{t('chat.agentQueuedAt')}: {formatDateTime(action.created_at)}</div>
          )}
          {action.completed_at && (
            <div>{t('chat.agentCompletedAt')}: {formatDateTime(action.completed_at)}</div>
          )}
        </div>
        {isActive && (
          <button
            type="button"
            disabled={!action.cancellable || cancelling}
            onClick={onCancel}
            title={!action.cancellable ? t('chat.agentCancelUnavailable') : ''}
            className="min-h-[36px] px-3 py-1.5 rounded-lg border border-error/40 text-error text-[11px] font-semibold inline-flex items-center gap-1.5 hover:bg-error-container/20 disabled:opacity-50 disabled:hover:bg-transparent"
          >
            <span className={`material-symbols-outlined text-[15px] ${cancelling ? 'animate-spin' : ''}`}>
              {cancelling ? 'progress_activity' : 'cancel'}
            </span>
            {cancelling ? t('chat.agentCancelling') : t('chat.agentCancel')}
          </button>
        )}
      </div>
      {status === 'executing' && (
        <p className="text-[10px] text-on-surface-variant">{t('chat.agentCancelUnavailable')}</p>
      )}
    </div>
  )
}
