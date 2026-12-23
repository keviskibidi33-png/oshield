import { useState, useRef, useEffect, useCallback } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { useAuth } from '../../contexts/AuthContext'
import { Modal } from '../../components/shared/Modal'
import { AIIcon } from '../../components/shared/AIIcon'
import { FormattedMessage } from '../../components/shared/FormattedMessage'
import { ApprovalSheet } from '../approvals/ApprovalSheet'
import { AgentActivityCard } from './AgentActivityCard'
import { sanitizeSensitiveText, sanitizeStructured } from '../../lib/sanitize'

const CHAT_TIMEOUT_MS = 50000
const ACTIVE_ACTION_STATUSES = new Set(['approved', 'executing'])
const RECENT_ACTION_WINDOW_MS = 30 * 60 * 1000
const CHAT_SESSION_STORAGE_KEY = 'ozyshield_chat_session_id'

export function ChatPanel({ nodeId = '', incidentContext = null }) {
  const { t, lang, formatRelativeTime } = useI18n()
  const { isOwner } = useAuth()
  const [sessionId, setSessionId] = useState('')
  const [sessions, setSessions] = useState([])
  const [sessionsLoading, setSessionsLoading] = useState(false)
  const [creatingSession, setCreatingSession] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(() => (typeof window === 'undefined' ? true : window.innerWidth >= 1024))
  const [messages, setMessages] = useState([])
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [progressStep, setProgressStep] = useState(0)
  const [error, setError] = useState('')
  const [materializedInc, setMaterializedInc] = useState(null)
  const [models, setModels] = useState([])
  const [aiMode, setAiMode] = useState('heuristic')
  const [selectedModel, setSelectedModel] = useState('auto')
  const [closedProposalIds, setClosedProposalIds] = useState(() => new Set())
  const [actions, setActions] = useState([])
  const [actionError, setActionError] = useState('')
  const [actionNotice, setActionNotice] = useState('')
  const [cancellingActionId, setCancellingActionId] = useState('')
  const bottomRef = useRef(null)
  const actionsRef = useRef(null)
  const composerRef = useRef(null)

  const refreshSessions = useCallback(async () => {
    setSessionsLoading(true)
    try {
      const result = await api.get('/chat/sessions')
      setSessions(Array.isArray(result) ? result : (Array.isArray(result?.sessions) ? result.sessions : []))
    } finally {
      setSessionsLoading(false)
    }
  }, [])

  useEffect(() => {
    bottomRef.current?.scrollIntoView?.({ behavior: 'smooth' })
  }, [messages, busy, progressStep])

  useEffect(() => {
    const composer = composerRef.current
    if (!composer) return
    composer.style.height = 'auto'
    composer.style.height = `${Math.min(composer.scrollHeight, 136)}px`
  }, [input])

  useEffect(() => {
    refreshSessions().catch(() => {})
  }, [refreshSessions])

  // Restore the active server-persisted conversation after reloads/navigation.
  useEffect(() => {
    const saved = localStorage.getItem(CHAT_SESSION_STORAGE_KEY)
    if (!saved) return undefined
    let active = true
    api.get(`/chat/sessions/${encodeURIComponent(saved)}/messages`)
      .then((history) => {
        if (!active || !Array.isArray(history)) return
        setSessionId(saved)
        setMessages(history.map((m) => ({ ...m, role: m.role })))
      })
      .catch(() => {
        if (active) localStorage.removeItem(CHAT_SESSION_STORAGE_KEY)
      })
    return () => { active = false }
  }, [])

  async function startNewConversation() {
    if (creatingSession) return
    setError('')
    setCreatingSession(true)
    try {
      const created = await api.post('/chat/sessions', { title: t('chat.newSession') })
      const id = created?.id || created?.session_id || created?.session?.id
      if (!id) throw new Error(t('chat.sessionCreateError'))
      setMessages([])
      setInput('')
      setClosedProposalIds(new Set())
      rememberSession(id)
      if (typeof window !== 'undefined' && window.innerWidth < 768) setHistoryOpen(false)
      await refreshSessions()
    } catch (e) {
      setError(e.message || t('chat.sessionCreateError'))
    } finally {
      setCreatingSession(false)
    }
  }

  async function openConversation(session) {
    if (!session?.id) return
    setError('')
    try {
      const result = await api.get(`/chat/sessions/${encodeURIComponent(session.id)}/messages`)
      const history = Array.isArray(result) ? result : (Array.isArray(result?.messages) ? result.messages : [])
      setSessionId(session.id)
      localStorage.setItem(CHAT_SESSION_STORAGE_KEY, session.id)
      setMessages(history.map((message) => ({ ...message, role: message.role })))
      setClosedProposalIds(new Set())
      if (typeof window !== 'undefined' && window.innerWidth < 768) setHistoryOpen(false)
    } catch (e) {
      setError(e.message || t('common.error'))
    }
  }

  async function deleteConversation(session) {
    if (!session?.id || !window.confirm(t('chat.deleteSessionConfirm'))) return
    setError('')
    try {
      await api.del(`/chat/sessions/${encodeURIComponent(session.id)}`)
      setSessions((previous) => previous.filter((item) => item.id !== session.id))
      if (sessionId === session.id) {
        localStorage.removeItem(CHAT_SESSION_STORAGE_KEY)
        setSessionId('')
        setMessages([])
        setClosedProposalIds(new Set())
      }
    } catch (e) {
      setError(e.message || t('common.error'))
    }
  }

  function rememberSession(id) {
    if (!id) return
    setSessionId(id)
    localStorage.setItem(CHAT_SESSION_STORAGE_KEY, id)
  }

  useEffect(() => {
    if (incidentContext?.id) {
      const prompt = t('chat.incidentPrefill', {
        service: incidentContext.service || '',
        node: incidentContext.node_id || '',
      })
      setInput((prev) => prev || prompt)
    }
  }, [incidentContext?.id, incidentContext?.service, incidentContext?.node_id, t])

  useEffect(() => {
    if (!isOwner) return undefined
    let active = true
    const loadAIModels = () => {
      api.get('/ai/models')
        .then((res) => {
          if (!active) return
          if (res?.mode) setAiMode(res.mode)
          if (Array.isArray(res?.models)) {
            setModels(res.models)
            setSelectedModel((prev) => {
              if (prev === 'auto') return prev
              return res.models.includes(prev) ? prev : 'auto'
            })
          }
        })
        .catch(() => {})
    }
    loadAIModels()
    window.addEventListener('ozyshield:ai-settings-updated', loadAIModels)
    return () => {
      active = false
      window.removeEventListener('ozyshield:ai-settings-updated', loadAIModels)
    }
  }, [isOwner])

  const refreshActions = useCallback(async () => {
    if (!isOwner) return
    try {
      const res = await api.get('/actions')
      setActions(Array.isArray(res) ? res : (res?.actions || []))
    } catch {
      // keep the last known activity while polling
    }
  }, [isOwner])

  useEffect(() => {
    if (!isOwner) return undefined
    refreshActions()
    const timer = setInterval(refreshActions, 2000)
    const onQueued = () => {
      setActionNotice(t('chat.agentAlreadyApproved'))
      refreshActions()
      setTimeout(() => actionsRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' }), 120)
    }
    const onUpdated = () => refreshActions()
    window.addEventListener('ozyshield:action-queued', onQueued)
    window.addEventListener('ozyshield:action-updated', onUpdated)
    return () => {
      clearInterval(timer)
      window.removeEventListener('ozyshield:action-queued', onQueued)
      window.removeEventListener('ozyshield:action-updated', onUpdated)
    }
  }, [isOwner, refreshActions, t])

  async function handleCancelAction(actionId) {
    if (!actionId || cancellingActionId) return
    setActionError('')
    setCancellingActionId(actionId)
    try {
      const updated = await api.post(`/actions/${actionId}/cancel`, {})
      setActions((prev) => prev.map((a) => (a.id === actionId ? { ...a, ...updated } : a)))
      window.dispatchEvent(new Event('ozyshield:action-updated'))
    } catch (e) {
      if (e?.code === 'action_not_cancellable') {
        setActionError(t('chat.agentCancelUnavailable'))
      } else {
        setActionError(e.message || t('chat.agentCancelError'))
      }
      await refreshActions()
    } finally {
      setCancellingActionId('')
    }
  }

  useEffect(() => {
    if (!busy) {
      setProgressStep(0)
      return undefined
    }
    setProgressStep(1)
    const t1 = setTimeout(() => setProgressStep(2), 500)
    const t2 = setTimeout(() => setProgressStep(3), 1200)
    return () => {
      clearTimeout(t1)
      clearTimeout(t2)
    }
  }, [busy])

  useEffect(() => {
    if (!materializedInc) return undefined
    const onKeyDown = (event) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        setMaterializedInc(null)
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [materializedInc])

  const quickPrompts = [
    { key: 'allOk', label: t('chat.quickAllOk'), isBrief: true },
    { key: 'summary', label: t('chat.quickSummary'), text: t('chat.quickSummary') },
    { key: 'preventive', label: t('chat.quickPreventive'), text: t('chat.quickPreventive') },
    { key: 'nodes', label: t('chat.quickNodes'), text: t('chat.quickNodes') },
  ]

  async function sendQuery(text, isBrief = false) {
    if (busy) return
    setError('')
    setBusy(true)

    if (isBrief) {
      const userTurn = { id: `u_${Date.now()}`, role: 'user', content: t('chat.quickAllOk') }
      setMessages((prev) => [...prev, userTurn])
      try {
        const res = await api.post(
          '/chat/health-brief',
          { session_id: sessionId, node_id: nodeId, lang, model: selectedModel },
          CHAT_TIMEOUT_MS
        )
        if (res.session_id) rememberSession(res.session_id)
        refreshSessions().catch(() => {})
        if (res.message) {
          setMessages((prev) => [...prev, { ...res.message, role: 'assistant' }])
        } else {
          setMessages((prev) => [
            ...prev,
            {
              id: `a_${Date.now()}`,
              role: 'assistant',
              content: res.reply,
              health_status: res.health_status,
              preventive_tips: res.preventive_tips,
              proposals: res.proposed_actions || [],
            },
          ])
        }
      } catch (e) {
        setError(e.message || t('common.error'))
      } finally {
        setBusy(false)
      }
      return
    }

    const trimmed = text.trim()
    if (!trimmed) {
      setBusy(false)
      return
    }
    const userTurn = { id: `u_${Date.now()}`, role: 'user', content: trimmed }
    setMessages((prev) => [...prev, userTurn])
    setInput('')

    try {
      const res = await api.post('/chat/messages', {
        session_id: sessionId,
        message: trimmed,
        node_id: nodeId,
        lang,
        model: selectedModel,
      }, CHAT_TIMEOUT_MS)
      if (res.session_id) rememberSession(res.session_id)
      refreshSessions().catch(() => {})
      if (res.message) setMessages((prev) => [...prev, res.message])
    } catch (e) {
      setError(e.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  function focusAgentActivity() {
    setActionNotice(t('chat.agentAlreadyApproved'))
    refreshActions()
    setTimeout(() => actionsRef.current?.scrollIntoView?.({ behavior: 'smooth', block: 'start' }), 100)
  }

  async function handleSolve(prop) {
    setError('')
    setActionError('')
    try {
      if (prop.id) {
        const inc = await api.post(`/chat/proposals/${prop.id}/materialize`, {})
        if (['resolved', 'rejected', 'annulled', 'cancelled'].includes(inc?.status)) {
          setClosedProposalIds((prev) => {
            const next = new Set(prev)
            next.add(prop.id)
            return next
          })
          setError(t('chat.closedProposal'))
          return
        }
        if (['approved', 'executing'].includes(inc?.status)) {
          setMaterializedInc(null)
          focusAgentActivity()
          return
        }
        setMaterializedInc(inc)
        return
      }
      if (prop.incident_id) {
        const list = await api.get('/incidents')
        const found = (list || []).find((i) => i.id === prop.incident_id)
        if (found) {
          if (['resolved', 'rejected', 'annulled', 'cancelled'].includes(found.status)) {
            const closedErr = new Error(t('chat.closedProposal'))
            closedErr.code = 'incident_closed'
            throw closedErr
          }
          if (['approved', 'executing'].includes(found.status)) {
            setMaterializedInc(null)
            focusAgentActivity()
            return
          }
          if (!found.proposed_action || found.manual_only) {
            throw new Error(t('chat.noProposalTarget'))
          }
          setMaterializedInc(found)
          return
        }
      }
      throw new Error(t('chat.noProposalTarget'))
    } catch (e) {
      if (e?.code === 'incident_closed') {
        if (prop.id) {
          setClosedProposalIds((prev) => {
            const next = new Set(prev)
            next.add(prop.id)
            return next
          })
        }
        setError(t('chat.closedProposal'))
        return
      }
      setError(e.message || t('chat.materializeError'))
    }
  }

  function healthBadge(status) {
    if (status === 'critical') return { text: t('chat.healthCritical'), cls: 'bg-error-container/50 text-error' }
    if (status === 'warning') return { text: t('chat.healthWarning'), cls: 'bg-tertiary-container/50 text-tertiary' }
    return { text: t('chat.healthOk'), cls: 'bg-success-container/50 text-success' }
  }

  const stepLabels = [
    t('chat.stepSnapshot'),
    t('chat.stepInvestigating'),
    t('chat.stepPlanning'),
  ]
  const visibleActions = actions
    .filter((a) => ACTIVE_ACTION_STATUSES.has(a.status) || (a.created_at && Date.now() - new Date(a.created_at).getTime() < RECENT_ACTION_WINDOW_MS))
    .slice(0, 3)

  const currentSession = sessions.find((session) => session.id === sessionId)
  const currentTitle = currentSession?.title ? sanitizeSensitiveText(currentSession.title) : t('chat.conversation')

  return (
    <div className="chat-panel relative flex h-full min-h-0">
      {historyOpen && (
        <button
          type="button"
          aria-label={t('common.close')}
          tabIndex={-1}
          onClick={() => setHistoryOpen(false)}
          className="absolute inset-0 z-20 cursor-default bg-[#142626]/25 backdrop-blur-[1px] md:hidden"
        />
      )}
      <aside
        className={`${historyOpen ? 'flex' : 'hidden'} absolute inset-y-0 left-0 z-30 w-[min(18rem,86%)] shrink-0 flex-col border-r border-outline-variant/75 bg-surface-container-lowest p-2.5 shadow-2xl md:static md:z-auto md:w-48 md:shadow-none lg:w-52`}
        aria-label={t('chat.history')}
      >
        <div className="flex items-center justify-between gap-1 px-1 pb-2">
          <span className="flex min-w-0 items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-on-surface-variant">
            <span className="material-symbols-outlined text-[16px] text-primary" aria-hidden="true">forum</span>
            <span className="truncate">{t('chat.history')}</span>
            {sessionsLoading ? (
              <span className="material-symbols-outlined animate-spin text-[14px]" aria-label={t('common.loading')}>progress_activity</span>
            ) : (
              <span className="font-mono text-[10px]">{sessions.length}</span>
            )}
          </span>
          <button
            type="button"
            onClick={() => setHistoryOpen(false)}
            aria-label={t('chat.toggleHistory')}
            title={t('chat.toggleHistory')}
            className="grid min-h-8 min-w-8 place-items-center rounded-lg text-on-surface-variant hover:bg-surface-container md:hidden"
          >
            <span className="material-symbols-outlined text-[17px]" aria-hidden="true">close</span>
          </button>
        </div>
        <button
          type="button"
          onClick={startNewConversation}
          disabled={creatingSession}
          className="mb-2 inline-flex min-h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-primary px-2.5 text-xs font-semibold text-on-primary hover:bg-primary/90 disabled:cursor-wait disabled:opacity-65 focus-visible:ring-2 focus-visible:ring-primary/50"
        >
          <span className={`material-symbols-outlined text-[17px] ${creatingSession ? 'animate-spin' : ''}`} aria-hidden="true">{creatingSession ? 'progress_activity' : 'add'}</span>
          <span className="truncate">{creatingSession ? t('chat.creatingSession') : t('chat.newSession')}</span>
        </button>
        <div className="min-h-0 flex-1 overflow-y-auto custom-scrollbar space-y-0.5 pr-0.5" role="list" aria-label={t('chat.history')}>
          {sessionsLoading && sessions.length === 0 && (
            <div className="space-y-2 p-1" role="status" aria-label={t('common.loading')}>
              {[0, 1, 2].map((item) => <div key={item} className="h-9 animate-pulse rounded-lg bg-surface-container-low" />)}
            </div>
          )}
          {!sessionsLoading && sessions.length === 0 && (
            <p className="px-1.5 py-3 text-[11px] leading-5 text-on-surface-variant">{t('chat.noSessions')}</p>
          )}
          {sessions.map((session) => {
            const title = sanitizeSensitiveText(session.title || session.id)
            const active = session.id === sessionId
            return (
              <div
                key={session.id}
                role="listitem"
                className={`group flex min-w-0 items-center gap-0.5 rounded-xl border ${active ? 'border-primary/25 bg-primary/10' : 'border-transparent hover:bg-surface-container-low'}`}
              >
                <button
                  type="button"
                  onClick={() => openConversation(session)}
                  className="min-h-10 min-w-0 flex-1 truncate rounded-lg px-2.5 text-left text-[11px] text-on-surface focus-visible:ring-2 focus-visible:ring-primary/45"
                  aria-current={active ? 'page' : undefined}
                  title={title}
                >
                  {title}
                </button>
                <button
                  type="button"
                  onClick={() => deleteConversation(session)}
                  aria-label={t('chat.deleteSession', { title })}
                  className="grid min-h-9 min-w-9 shrink-0 place-items-center rounded-lg text-on-surface-variant opacity-70 hover:bg-error-container/40 hover:text-error hover:opacity-100 focus-visible:ring-2 focus-visible:ring-error/40"
                >
                  <span className="material-symbols-outlined text-[15px]" aria-hidden="true">delete</span>
                </button>
              </div>
            )
          })}
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex shrink-0 items-center justify-between gap-2 border-b border-outline-variant/75 pb-2.5">
          <div className="flex min-w-0 items-center gap-1.5">
            <button
              type="button"
              onClick={() => setHistoryOpen((value) => !value)}
              aria-label={t('chat.toggleHistory')}
              aria-expanded={historyOpen}
              title={t('chat.toggleHistory')}
              className="grid min-h-9 min-w-9 shrink-0 place-items-center rounded-lg text-primary hover:bg-primary/10 focus-visible:ring-2 focus-visible:ring-primary/45"
            >
              <span className="material-symbols-outlined text-[19px]" aria-hidden="true">{historyOpen ? 'menu_open' : 'history'}</span>
            </button>
            <div className="min-w-0">
              <div className="truncate text-xs font-semibold text-on-surface">{currentTitle}</div>
              <div className="truncate text-[10px] text-on-surface-variant">{t('chat.sessionCount', { count: sessions.length })}</div>
            </div>
          </div>
          {!historyOpen && (
            <button
              type="button"
              onClick={startNewConversation}
              disabled={creatingSession}
              aria-label={t('chat.newSession')}
              title={t('chat.newSession')}
              className="grid min-h-9 min-w-9 shrink-0 place-items-center rounded-lg border border-outline-variant/70 text-primary hover:bg-primary/10 disabled:opacity-50"
            >
              <span className={`material-symbols-outlined text-[18px] ${creatingSession ? 'animate-spin' : ''}`} aria-hidden="true">{creatingSession ? 'progress_activity' : 'add'}</span>
            </button>
          )}
        </div>

        {/* Messages */}
      <div
        className="flex-1 overflow-y-auto custom-scrollbar py-4"
        role="log"
        aria-live="polite"
        aria-relevant="additions text"
        aria-label={t('chat.conversation')}
      >
        <div className="space-y-4">
        {visibleActions.length > 0 && (
          <div ref={actionsRef} className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-primary">
                <span className="material-symbols-outlined text-[16px]">memory</span>
                {t('chat.agentActivityTitle')}
              </div>
              <span className="inline-flex items-center gap-1 text-[10px] text-success">
                <span className="w-1.5 h-1.5 rounded-full bg-success" />
                {t('chat.agentActivityLive')}
              </span>
            </div>
            {actionNotice && (
              <p className="text-[11px] text-primary bg-primary/10 border border-primary/25 rounded-xl px-3 py-2">
                {actionNotice}
              </p>
            )}
            {actionError && (
              <p className="text-[11px] text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">
                {actionError}
              </p>
            )}
            {visibleActions.map((act) => (
              <AgentActivityCard
                key={act.id}
                action={act}
                cancelling={cancellingActionId === act.id}
                onCancel={() => handleCancelAction(act.id)}
              />
            ))}
          </div>
        )}

        {messages.length === 0 && visibleActions.length === 0 && (
          <div className="chat-empty mx-auto flex max-w-[34rem] flex-col items-start py-8 text-left sm:py-12">
            <span className="mb-5 grid h-12 w-12 place-items-center rounded-2xl bg-primary/10 text-primary">
              <AIIcon size={27} />
            </span>
            <h2 className="text-xl font-bold tracking-tight text-on-surface sm:text-2xl">{t('chat.emptyTitle')}</h2>
            <p className="mt-2 max-w-lg text-sm leading-6 text-on-surface-variant">{t('chat.emptyText')}</p>
            <p className="mb-3 mt-7 text-[10px] font-semibold uppercase tracking-[.16em] text-on-surface-variant">{t('chat.tryPrompt')}</p>
            <div className="grid w-full grid-cols-1 gap-2 sm:grid-cols-2">
              {quickPrompts.map((q) => (
                <button
                  key={q.key}
                  type="button"
                  disabled={busy}
                  onClick={() => sendQuery(q.text || q.label, q.isBrief)}
                  className="flex min-h-11 items-center justify-between gap-2 rounded-xl border border-outline-variant/75 bg-surface-container-lowest/70 px-3.5 text-left text-xs font-medium text-on-surface transition-colors hover:border-primary/40 hover:bg-primary/5 disabled:cursor-not-allowed disabled:opacity-50 focus-visible:ring-2 focus-visible:ring-primary/45"
                >
                  <span>{q.label}</span>
                  <span className="material-symbols-outlined text-[16px] text-primary" aria-hidden="true">arrow_forward</span>
                </button>
              ))}
            </div>
          </div>
        )}

        {messages.map((m) => (
          <div key={m.id} className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'}`}>
            <span className={`mb-1.5 px-1 text-[10px] font-semibold tracking-wide ${m.role === 'user' ? 'text-on-surface-variant' : 'text-primary'}`}>
              {m.role === 'user' ? t('chat.youLabel') : t('chat.assistantLabel')}
            </span>
            <div
              className={`max-w-[96%] space-y-2.5 rounded-2xl p-3.5 text-sm sm:max-w-[88%] ${
                m.role === 'user'
                  ? 'rounded-br-md bg-primary text-on-primary'
                  : 'chat-assistant-message rounded-bl-md border-l-2 border-primary/35 bg-surface-container-low/65 text-on-surface'
              }`}
            >
              {m.role === 'assistant' && (m.health_status || m.provider || m.model) && (
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    {m.health_status && (
                      <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold ${healthBadge(m.health_status).cls}`}>
                        <span className="material-symbols-outlined text-[14px]">
                          {m.health_status === 'ok' ? 'verified_user' : 'warning'}
                        </span>
                        {healthBadge(m.health_status).text}
                      </span>
                    )}
                    {m.fallback ? (
                      <span className="text-[10px] text-tertiary">{t('chat.fallbackNotice')}</span>
                    ) : m.provider === 'openai_compat' && m.model ? (
                      <span className="text-[10px] text-on-surface-variant">{t('chat.respondedBy', { model: m.model })}</span>
                    ) : (
                      <span className="text-[10px] text-on-surface-variant">{t('chat.heuristicNoProvider')}</span>
                    )}
                  </div>
                  {m.fallback && m.fallback_reason && (
                    <p className="text-[10px] text-tertiary">{t('chat.fallbackReason', { reason: m.fallback_reason })}</p>
                  )}
                </div>
              )}

              <FormattedMessage text={m.content} inheritColor={m.role === 'user'} />

              {m.role === 'assistant' && m.referenced_nodes?.length > 0 && (
                <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                  <span className="text-[10px] font-semibold uppercase tracking-wider text-on-surface-variant">{t('chat.referencedNodes')}:</span>
                  {m.referenced_nodes.map((nodeId) => (
                    <Link
                      key={nodeId}
                      to={`/nodes/${encodeURIComponent(nodeId)}`}
                      className="inline-flex items-center gap-1 rounded-full border border-primary/35 bg-primary/10 px-2.5 py-1 font-mono text-[11px] font-semibold text-primary hover:bg-primary/20 focus-visible:ring-2 focus-visible:ring-primary/45"
                    >
                      <span className="material-symbols-outlined text-[13px]" aria-hidden="true">dns</span>
                      {sanitizeSensitiveText(nodeId)}
                    </Link>
                  ))}
                </div>
              )}

              {m.role === 'assistant' && m.audit_highlights?.length > 0 && (
                <div className="rounded-xl border border-tertiary/35 bg-tertiary-container/20 px-3 py-2.5 space-y-1.5">
                  <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-tertiary">
                    <span className="material-symbols-outlined text-[15px]" aria-hidden="true">policy</span>
                    {t('chat.auditRecentTitle')}
                  </div>
                  <ul className="space-y-1">
                    {m.audit_highlights.map((item, idx) => (
                      <li key={`${item.timestamp}-${idx}`} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px]">
                        <span className="font-mono font-semibold text-on-surface">{sanitizeSensitiveText(item.event)}</span>
                        {item.target && <span className="font-mono text-on-surface-variant truncate max-w-[14rem]">{sanitizeSensitiveText(item.target)}</span>}
                        {item.timestamp && <span className="text-[10px] text-on-surface-variant/80">{formatRelativeTime(item.timestamp)}</span>}
                      </li>
                    ))}
                  </ul>
                </div>
              )}

              {m.incident_feedback?.length > 0 && (
                <div className="pt-2 border-t border-outline-variant/60 space-y-2">
                  <div className="text-[11px] font-semibold uppercase text-primary">{t('chat.incidentFeedbackTitle')}</div>
                  {m.incident_feedback.map((fb, fbIdx) => (
                    <div key={fb.incident_id || fbIdx} className="border-t border-outline-variant/55 py-3 space-y-2">
                      <div className="flex items-center justify-between gap-2 flex-wrap">
                        <div className="flex items-center gap-1.5 min-w-0">
                          <span className="material-symbols-outlined text-primary text-[16px]">troubleshoot</span>
                          <span className="font-mono text-xs font-bold text-on-surface truncate">{fb.node_id} · {fb.service}</span>
                        </div>
                        <span className="text-[10px] font-mono uppercase text-on-surface-variant">{fb.status}</span>
                      </div>
                      {fb.diagnosis && (
                        <p className="text-xs text-on-surface">
                          <span className="font-semibold text-on-surface-variant">{t('chat.diagnosisLabel')}: </span>
                          {sanitizeSensitiveText(fb.diagnosis)}
                        </p>
                      )}
                      {fb.evidence?.length > 0 && (
                        <div className="space-y-1">
                          <div className="text-[10px] font-semibold uppercase text-on-surface-variant">{t('chat.evidenceLabel')}</div>
                          <ul className="space-y-0.5">
                            {fb.evidence.map((ev, evIdx) => (
                              <li key={evIdx} className="text-[11px] font-mono text-on-surface-variant break-words">- {sanitizeSensitiveText(ev)}</li>
                            ))}
                          </ul>
                        </div>
                      )}
                      {fb.plan?.length > 0 && (
                        <div className="space-y-1">
                          <div className="text-[10px] font-semibold uppercase text-primary">{t('chat.planLabel')}</div>
                          <ol className="list-decimal pl-4 space-y-0.5">
                            {fb.plan.map((step, stepIdx) => (
                              <li key={stepIdx} className="text-xs text-on-surface leading-relaxed">{sanitizeSensitiveText(step)}</li>
                            ))}
                          </ol>
                        </div>
                      )}
                      {fb.verification && (
                        <div className="space-y-1 rounded-lg border border-success/30 bg-success-container/15 px-2.5 py-2">
                          <div className="text-[10px] font-semibold uppercase text-success">{t('incident.verificationTitle')}</div>
                          <p className="text-[11px] text-on-surface leading-relaxed">{sanitizeSensitiveText(fb.verification)}</p>
                        </div>
                      )}
                      {fb.proposed_action && (
                        <div className="flex flex-wrap items-center gap-2 text-[11px]">
                          <span className="font-mono font-semibold text-primary">{fb.proposed_action}</span>
                          {fb.risk && (
                            <span className={`px-2 py-0.5 rounded-full text-[10px] font-semibold ${fb.risk === 'high' ? 'bg-error-container/40 text-error' : 'bg-tertiary-container/40 text-tertiary'}`}>
                              {fb.risk === 'high' ? t('approval.riskHigh') : t('approval.riskMedium')}
                            </span>
                          )}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}

              {m.preventive_tips?.length > 0 && (
                <details className="chat-preventive group pt-2 border-t border-outline-variant/60">
                  <summary className="flex min-h-8 cursor-pointer list-none items-center justify-between gap-2 rounded-lg px-1 text-[11px] font-semibold uppercase text-on-surface-variant hover:text-on-surface focus-visible:ring-2 focus-visible:ring-primary/40">
                    <span className="flex min-w-0 items-center gap-1.5">
                      <span className="material-symbols-outlined text-primary text-[16px]" aria-hidden="true">tips_and_updates</span>
                      <span className="truncate">{t('chat.preventiveTips')}</span>
                      <span className="font-mono text-[10px] normal-case">({m.preventive_tips.length})</span>
                    </span>
                    <span className="material-symbols-outlined text-[18px] transition-transform group-open:rotate-180" aria-hidden="true">expand_more</span>
                  </summary>
                  <ul className="mt-1.5 space-y-1">
                    {m.preventive_tips.map((tip, idx) => (
                      <li key={idx} className="text-xs text-on-surface-variant flex items-start gap-1.5">
                        <span className="material-symbols-outlined text-primary text-[14px] mt-0.5" aria-hidden="true">tips_and_updates</span>
                        <span>{tip}</span>
                      </li>
                    ))}
                  </ul>
                </details>
              )}

              {m.proposals?.length > 0 && (
                <div className="pt-2 border-t border-outline-variant/60 space-y-2">
                  <div className="text-[11px] font-semibold uppercase text-primary">{t('chat.proposedActions')}</div>
                  {m.proposals.map((prop, idx) => {
                    const isClosed = prop.id ? closedProposalIds.has(prop.id) : false
                    const propRisk = prop.risk === 'high' ? t('approval.riskHigh') : t('approval.riskMedium')
                    const paramKeys = prop.params ? Object.keys(prop.params) : []
                    return (
                      <div key={prop.id || idx} className="border-t border-outline-variant/55 py-3 space-y-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-xs font-bold text-on-surface">{prop.action_id}</span>
                          <span className="text-[10px] font-mono text-on-surface-variant">{prop.node_id}</span>
                        </div>
                        {prop.risk && (
                          <span className={`inline-flex px-2 py-0.5 rounded-full text-[10px] font-semibold ${prop.risk === 'high' ? 'bg-error-container/40 text-error' : 'bg-tertiary-container/40 text-tertiary'}`}>
                            {propRisk}
                          </span>
                        )}
                          {prop.rationale && <p className="text-xs text-on-surface-variant">{sanitizeSensitiveText(prop.rationale)}</p>}
                        {paramKeys.length > 0 && (
                          <pre className="p-2 rounded-lg bg-surface-container-lowest border border-outline-variant font-mono text-[10px] text-on-surface overflow-x-auto">
                            {sanitizeStructured(prop.params)}
                          </pre>
                        )}
                        {isClosed ? (
                          <p className="text-[11px] text-error">{t('chat.closedProposal')}</p>
                        ) : isOwner ? (
                          <button
                            type="button"
                            onClick={() => handleSolve(prop)}
                            className="w-full min-h-[40px] py-1.5 px-3 rounded-lg bg-primary text-on-primary text-xs font-semibold flex items-center justify-center gap-1.5 hover:opacity-90"
                          >
                            <span className="material-symbols-outlined text-[16px]">build</span>
                            {t('chat.solveAction')}
                          </button>
                        ) : (
                          <span className="text-[11px] text-on-surface-variant">{t('chat.ownerOnlyNote')}</span>
                        )}
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          </div>
        ))}

        {busy && (
          <div className="rounded-xl bg-primary/5 px-3 py-3 space-y-1.5" role="status" aria-live="polite">
            {stepLabels.map((label, idx) => {
              const stepNum = idx + 1
              const done = progressStep > stepNum
              const active = progressStep === stepNum
              return (
                <div key={label} className={`flex items-center gap-2 text-xs ${active ? 'text-primary font-medium' : done ? 'text-success' : 'text-on-surface-variant/50'}`}>
                  <span className={`material-symbols-outlined text-[15px] ${active ? 'animate-spin' : ''}`}>
                    {done ? 'check_circle' : active ? 'progress_activity' : 'radio_button_unchecked'}
                  </span>
                  <span>{label}</span>
                </div>
              )
            })}
          </div>
        )}
        {error && <p role="alert" className="border-l-2 border-error/70 bg-error-container/25 px-3 py-2 text-xs text-error">{error}</p>}
        <div ref={bottomRef} />
        </div>
      </div>

      {/* Input + Model selector */}
      <form
        onSubmit={(event) => { event.preventDefault(); sendQuery(input, false) }}
        className="shrink-0 space-y-2 border-t border-outline-variant/75 pt-3"
      >
        <div className="rounded-2xl border border-outline-variant bg-surface-container-lowest shadow-[0_4px_16px_rgb(26_48_39_/_0.055)] transition-shadow focus-within:border-primary/60 focus-within:shadow-[0_0_0_3px_rgb(24_91_82_/_0.08)]">
          <textarea
            ref={composerRef}
            rows={1}
            value={input}
            onChange={(event) => setInput(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault()
                if (!busy && input.trim()) event.currentTarget.form?.requestSubmit()
              }
            }}
            aria-label={t('chat.askPlaceholder')}
            aria-describedby="chat-composer-hint"
            aria-keyshortcuts="Enter"
            placeholder={t('chat.askPlaceholder')}
            className="max-h-[136px] min-h-[48px] w-full resize-none overflow-y-auto border-0 bg-transparent px-3.5 pb-1 pt-3 text-sm leading-6 text-on-surface outline-none placeholder:text-on-surface-variant/75 focus:border-0 focus:ring-0"
          />
          <div className="flex items-center justify-between gap-2 px-2 pb-2">
            <span id="chat-composer-hint" className="px-1 text-[10px] text-on-surface-variant">{t('chat.composerHint')}</span>
            <button
              type="submit"
              disabled={busy || !input.trim()}
              className="inline-flex min-h-10 shrink-0 items-center justify-center gap-1.5 rounded-xl bg-primary px-3.5 text-xs font-semibold text-on-primary transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {busy
                ? <span className="material-symbols-outlined animate-spin text-[16px]" aria-hidden="true">progress_activity</span>
                : <span className="material-symbols-outlined text-[16px]" aria-hidden="true">arrow_upward</span>}
              <span>{t('chat.send')}</span>
            </button>
          </div>
        </div>

        <div className="flex items-center justify-between gap-2 px-1 text-[11px] text-on-surface-variant">
          <div className="flex items-center gap-1.5">
            <AIIcon size={14} />
            <span>{t('chat.modelLabel')}:</span>
          </div>
          {aiMode === 'openai_compat' && models.length > 0 ? (
            <select
              aria-label={t('chat.modelLabel')}
              value={selectedModel}
              onChange={(e) => setSelectedModel(e.target.value)}
              className="px-2 py-1 rounded-lg bg-surface-container-low border border-outline-variant text-on-surface font-mono text-[11px] max-w-[220px] truncate"
            >
              <option value="auto">{t('chat.modelAuto')}</option>
              {models.map((m) => (
                <option key={m} value={m}>{m}</option>
              ))}
            </select>
          ) : (
            <span className="font-mono text-[11px]">{t('chat.heuristicMode')}</span>
          )}
        </div>
      </form>

      <div data-chat-approval-open={materializedInc ? 'true' : undefined}>
        <Modal open={!!materializedInc} onClose={() => setMaterializedInc(null)} title={t('approval.proposedAction')}>
          {materializedInc && (
            <ApprovalSheet
              incident={materializedInc}
              onCompleted={(status, action) => {
                setMaterializedInc(null)
                if (status === 'approved') {
                  setActionNotice('')
                  refreshActions()
                  window.dispatchEvent(new CustomEvent('ozyshield:action-queued', { detail: action || null }))
                  window.dispatchEvent(new Event('ozyshield:action-updated'))
                } else if (status === 'rejected') {
                  window.dispatchEvent(new Event('ozyshield:action-updated'))
                }
              }}
            />
          )}
        </Modal>
      </div>
      </div>
    </div>
  )
}
