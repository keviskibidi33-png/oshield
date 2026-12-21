import { useState, useRef, useEffect } from 'react'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { useAuth } from '../../contexts/AuthContext'
import { Modal } from '../../components/shared/Modal'
import { AIIcon } from '../../components/shared/AIIcon'
import { ApprovalSheet } from '../approvals/ApprovalSheet'

const CHAT_TIMEOUT_MS = 30000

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
  const bottomRef = useRef(null)

  useEffect(() => {
    bottomRef.current?.scrollIntoView?.({ behavior: 'smooth' })
  }, [messages, busy, progressStep])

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
    if (!isOwner) return
    api.get('/ai/models')
      .then((res) => {
        if (res?.mode) setAiMode(res.mode)
        if (Array.isArray(res?.models)) setModels(res.models)
      })
      .catch(() => {})
  }, [isOwner])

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
        const res = await api.post('/chat/health-brief', { node_id: nodeId, lang, model: selectedModel }, CHAT_TIMEOUT_MS)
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
      if (res.session_id) setSessionId(res.session_id)
      if (res.message) setMessages((prev) => [...prev, res.message])
    } catch (e) {
      setError(e.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  async function handleSolve(prop) {
    setError('')
    try {
      if (prop.id) {
        const inc = await api.post(`/chat/proposals/${prop.id}/materialize`, {})
        setMaterializedInc(inc)
        return
      }
      if (prop.incident_id) {
        const list = await api.get('/incidents')
        const found = (list || []).find((i) => i.id === prop.incident_id)
        if (found) {
          setMaterializedInc({
            ...found,
            proposed_action: found.proposed_action || prop.action_id,
            proposed_params: found.proposed_params || prop.params || {},
            manual_only: false,
          })
          return
        }
      }
      setMaterializedInc({
        id: prop.incident_id || `inc_chat_${Date.now()}`,
        node_id: prop.node_id,
        proposed_action: prop.action_id,
        proposed_params: prop.params || {},
        manual_only: false,
      })
    } catch (e) {
      setError(e.message || t('common.error'))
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
            onClick={() => { setMessages([]); setSessionId('') }}
            className="ml-auto px-2.5 py-1.5 rounded-full text-[11px] text-on-surface-variant hover:text-on-surface"
          >
            {t('chat.clearChat')}
          </button>
        )}
      </div>

      {/* Messages */}
      <div className="flex-1 overflow-y-auto custom-scrollbar py-4 space-y-4">
        {messages.length === 0 && (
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
              {m.role === 'assistant' && m.health_status && (
                <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold ${healthBadge(m.health_status).cls}`}>
                  <span className="material-symbols-outlined text-[14px]">
                    {m.health_status === 'ok' ? 'verified_user' : 'warning'}
                  </span>
                  {healthBadge(m.health_status).text}
                </span>
              )}

              <p className="whitespace-pre-wrap leading-relaxed text-xs md:text-sm">{m.content}</p>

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
                  {m.proposals.map((prop, idx) => (
                    <div key={prop.id || idx} className="p-2.5 rounded-xl bg-surface-container-low border border-outline-variant space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono text-xs font-bold text-on-surface">{prop.action_id}</span>
                        <span className="text-[10px] font-mono text-on-surface-variant">{prop.node_id}</span>
                      </div>
                      {prop.rationale && <p className="text-xs text-on-surface-variant">{prop.rationale}</p>}
                      {isOwner ? (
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
                  ))}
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
          <ApprovalSheet incident={materializedInc} onCompleted={() => setMaterializedInc(null)} />
        )}
      </Modal>
    </div>
  )
}
