import { useState, useRef, useEffect, useCallback } from 'react'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { useAuth } from '../../contexts/AuthContext'
import { Modal } from '../../components/shared/Modal'
import { AIIcon } from '../../components/shared/AIIcon'
import { ApprovalSheet } from '../approvals/ApprovalSheet'
import { AgentActivityCard } from './AgentActivityCard'

const CHAT_TIMEOUT_MS = 30000
const ACTIVE_ACTION_STATUSES = new Set(['approved', 'executing'])
const RECENT_ACTION_WINDOW_MS = 30 * 60 * 1000
const CHAT_SESSION_STORAGE_KEY = 'ozyshield_chat_session_id'

export function ChatPanel({ nodeId = '', incidentContext = null }) {
  const { t, lang } = useI18n()
  const { isOwner } = useAuth()
  const [sessionId, setSessionId] = useState('')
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

  useEffect(() => {
    bottomRef.current?.scrollIntoView?.({ behavior: 'smooth' })
  }, [messages, busy, progressStep])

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

  function startNewConversation() {
    localStorage.removeItem(CHAT_SESSION_STORAGE_KEY)
    setMessages([])
    setSessionId('')
    setClosedProposalIds(new Set())
    setError('')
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
        if (['resolved', 'rejected', 'annulled'].includes(inc?.status)) {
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
          if (['resolved', 'rejected', 'annulled'].includes(found.status)) {
            const closedErr = new Error(t('chat.closedProposal'))
            closedErr.code = 'incident_closed'
            throw closedErr
          }
          if (['approved', 'executing'].includes(found.status)) {
            setMaterializedInc(null)
            focusAgentActivity()
            return
          }
          setMaterializedInc({
            ...found,
            proposed_action: found.proposed_action || prop.action_id,
            proposed_params: found.proposed_params || prop.params || {},
            manual_only: false,
          })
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

  return (
    <div className="flex flex-col h-full">
      {/* Quick chips */}
      <div className="flex flex-wrap gap-1.5 pb-3 border-b border-outline-variant">
        {quickPrompts.map((q) => (
          <button
            key={q.key}
            type="button"
            disabled={busy}
            onClick={() => sendQuery(q.text || q.label, q.isBrief)}
            className="px-3 py-1.5 rounded-full bg-surface-container-low hover:bg-surface-container border border-outline-variant text-xs font-medium text-on-surface transition-colors disabled:opacity-50"
          >
            {q.label}
          </button>
        ))}
        {messages.length > 0 && (
          <button
            type="button"
            onClick={startNewConversation}
            className="ml-auto px-2.5 py-1.5 rounded-full text-[11px] text-on-surface-variant hover:text-on-surface"
          >
            {t('chat.clearChat')}
          </button>
        )}
      </div>

      {/* Messages */}
      <div className="flex-1 overflow-y-auto custom-scrollbar py-4 space-y-4">
        {visibleActions.length > 0 && (
          <div ref={actionsRef} className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-primary">
                <span className="material-symbols-outlined text-[16px]">memory</span>
                {t('chat.agentActivityTitle')}
              </div>
              <span className="inline-flex items-center gap-1 text-[10px] text-success">
                <span className="w-1.5 h-1.5 rounded-full bg-success animate-pulse" />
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
          <div className="py-10 text-center space-y-2 text-on-surface-variant">
            <AIIcon size={36} className="text-primary mx-auto" />
            <p className="text-sm font-medium text-on-surface">{t('chat.title')}</p>
            <p className="text-xs max-w-xs mx-auto">{t('chat.subtitle')}</p>
          </div>
        )}

        {messages.map((m) => (
          <div key={m.id} className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'}`}>
            <div
              className={`max-w-[94%] rounded-2xl p-3.5 text-sm space-y-2.5 ${
                m.role === 'user'
                  ? 'bg-primary text-on-primary rounded-br-sm'
                  : 'tonal-card text-on-surface rounded-bl-sm'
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

              <p className="whitespace-pre-wrap leading-relaxed text-xs md:text-sm">{m.content}</p>

              {m.incident_feedback?.length > 0 && (
                <div className="pt-2 border-t border-outline-variant/60 space-y-2">
                  <div className="text-[11px] font-semibold uppercase text-primary">{t('chat.incidentFeedbackTitle')}</div>
                  {m.incident_feedback.map((fb, fbIdx) => (
                    <div key={fb.incident_id || fbIdx} className="p-3 rounded-xl bg-surface-container-low border border-outline-variant space-y-2">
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
                          {fb.diagnosis}
                        </p>
                      )}
                      {fb.evidence?.length > 0 && (
                        <div className="space-y-1">
                          <div className="text-[10px] font-semibold uppercase text-on-surface-variant">{t('chat.evidenceLabel')}</div>
                          <ul className="space-y-0.5">
                            {fb.evidence.map((ev, evIdx) => (
                              <li key={evIdx} className="text-[11px] font-mono text-on-surface-variant break-words">• {ev}</li>
                            ))}
                          </ul>
                        </div>
                      )}
                      {fb.plan?.length > 0 && (
                        <div className="space-y-1">
                          <div className="text-[10px] font-semibold uppercase text-primary">{t('chat.planLabel')}</div>
                          <ol className="list-decimal pl-4 space-y-0.5">
                            {fb.plan.map((step, stepIdx) => (
                              <li key={stepIdx} className="text-xs text-on-surface leading-relaxed">{step}</li>
                            ))}
                          </ol>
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
                <div className="pt-2 border-t border-outline-variant/60 space-y-1">
                  <div className="text-[11px] font-semibold uppercase text-on-surface-variant">{t('chat.preventiveTips')}</div>
                  <ul className="space-y-1">
                    {m.preventive_tips.map((tip, idx) => (
                      <li key={idx} className="text-xs text-on-surface-variant flex items-start gap-1.5">
                        <span className="material-symbols-outlined text-primary text-[14px] mt-0.5">tips_and_updates</span>
                        <span>{tip}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}

              {m.proposals?.length > 0 && (
                <div className="pt-2 border-t border-outline-variant/60 space-y-2">
                  <div className="text-[11px] font-semibold uppercase text-primary">{t('chat.proposedActions')}</div>
                  {m.proposals.map((prop, idx) => {
                    const isClosed = prop.id ? closedProposalIds.has(prop.id) : false
                    const propRisk = prop.risk === 'high' ? t('approval.riskHigh') : t('approval.riskMedium')
                    const paramKeys = prop.params ? Object.keys(prop.params) : []
                    return (
                      <div key={prop.id || idx} className="p-2.5 rounded-xl bg-surface-container-low border border-outline-variant space-y-2">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-xs font-bold text-on-surface">{prop.action_id}</span>
                          <span className="text-[10px] font-mono text-on-surface-variant">{prop.node_id}</span>
                        </div>
                        {prop.risk && (
                          <span className={`inline-flex px-2 py-0.5 rounded-full text-[10px] font-semibold ${prop.risk === 'high' ? 'bg-error-container/40 text-error' : 'bg-tertiary-container/40 text-tertiary'}`}>
                            {propRisk}
                          </span>
                        )}
                        {prop.rationale && <p className="text-xs text-on-surface-variant">{prop.rationale}</p>}
                        {paramKeys.length > 0 && (
                          <pre className="p-2 rounded-lg bg-surface-container-lowest border border-outline-variant font-mono text-[10px] text-on-surface overflow-x-auto">
                            {JSON.stringify(prop.params, null, 2)}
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
          <div className="tonal-card p-3 rounded-xl space-y-1.5">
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
        {error && <p className="text-xs text-error">{error}</p>}
        <div ref={bottomRef} />
      </div>

      {/* Input + Model selector */}
      <form
        onSubmit={(e) => { e.preventDefault(); sendQuery(input, false) }}
        className="pt-3 border-t border-outline-variant space-y-2"
      >
        <div className="flex gap-2">
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder={t('chat.askPlaceholder')}
            className="flex-1 min-h-[44px] px-3.5 py-2 rounded-xl bg-surface-container-low border border-outline-variant text-sm text-on-surface outline-none focus:border-primary"
          />
          <button
            type="submit"
            disabled={busy || !input.trim()}
            className="min-h-[44px] px-4 rounded-xl bg-primary text-on-primary text-xs font-semibold disabled:opacity-50"
          >
            {t('chat.send')}
          </button>
        </div>

        <div className="flex items-center justify-between gap-2 text-[11px] text-on-surface-variant">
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
  )
}
