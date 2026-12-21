import { useState, useRef, useEffect } from 'react'
import { api } from '../../lib/api'
import { useI18n } from '../../contexts/I18nContext'
import { useAuth } from '../../contexts/AuthContext'
import { Modal } from '../../components/shared/Modal'
import { ApprovalSheet } from '../approvals/ApprovalSheet'

const CHAT_TIMEOUT_MS = 30000

export function ChatPanel({ nodeId = '' }) {
  const { t, lang } = useI18n()
  const { isOwner } = useAuth()
  const [sessionId, setSessionId] = useState('')
  const [messages, setMessages] = useState([])
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [materializedInc, setMaterializedInc] = useState(null)
  const bottomRef = useRef(null)

  useEffect(() => {
    bottomRef.current?.scrollIntoView?.({ behavior: 'smooth' })
  }, [messages, busy])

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
        const res = await api.post('/chat/health-brief', { node_id: nodeId, lang }, CHAT_TIMEOUT_MS)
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
      }, CHAT_TIMEOUT_MS)
      if (res.session_id) setSessionId(res.session_id)
      if (res.message) setMessages((prev) => [...prev, res.message])
    } catch (e) {
      setError(e.message || t('common.error'))
    } finally {
      setBusy(false)
    }
  }

  async function handleMaterialize(proposal) {
    setError('')
    try {
      const inc = await api.post(`/chat/proposals/${proposal.id}/materialize`, {})
      setMaterializedInc(inc)
    } catch (e) {
      setError(e.message || t('common.error'))
    }
  }

  function healthBadge(status) {
    if (status === 'critical') return { text: t('chat.healthCritical'), cls: 'bg-error-container/50 text-error' }
    if (status === 'warning') return { text: t('chat.healthWarning'), cls: 'bg-tertiary-container/50 text-tertiary' }
    return { text: t('chat.healthOk'), cls: 'bg-success-container/50 text-success' }
  }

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
            <span className="material-symbols-outlined text-primary text-[36px]">smart_toy</span>
            <p className="text-sm font-medium text-on-surface">{t('chat.title')}</p>
            <p className="text-xs max-w-xs mx-auto">{t('chat.subtitle')}</p>
          </div>
        )}

        {messages.map((m) => (
          <div key={m.id} className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'}`}>
            <div
              className={`max-w-[92%] rounded-2xl p-3.5 text-sm space-y-2.5 ${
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
                    <div key={prop.id || idx} className="p-2.5 rounded-xl bg-surface-container-low border border-outline-variant space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono text-xs font-bold text-on-surface">{prop.action_id}</span>
                        <span className="text-[10px] font-mono text-on-surface-variant">{prop.node_id}</span>
                      </div>
                      {prop.rationale && <p className="text-xs text-on-surface-variant">{prop.rationale}</p>}
                      {prop.id && (
                        isOwner ? (
                          <button
                            type="button"
                            onClick={() => handleMaterialize(prop)}
                            className="w-full min-h-[38px] py-1.5 px-3 rounded-lg bg-primary text-on-primary text-xs font-semibold"
                          >
                            {t('chat.prepareApproval')}
                          </button>
                        ) : (
                          <span className="text-[11px] text-on-surface-variant">{t('chat.ownerOnlyNote')}</span>
                        )
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        ))}

        {busy && (
          <div className="text-xs text-on-surface-variant flex items-center gap-2">
            <span className="material-symbols-outlined animate-spin text-[16px] text-primary">progress_activity</span>
            {t('chat.thinking')}
          </div>
        )}
        {error && <p className="text-xs text-error">{error}</p>}
        <div ref={bottomRef} />
      </div>

      {/* Input */}
      <form
        onSubmit={(e) => { e.preventDefault(); sendQuery(input, false) }}
        className="pt-3 border-t border-outline-variant flex gap-2"
      >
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
      </form>

      <Modal open={!!materializedInc} onClose={() => setMaterializedInc(null)} title={t('approval.proposedAction')}>
        {materializedInc && (
          <ApprovalSheet incident={materializedInc} onCompleted={() => setMaterializedInc(null)} />
        )}
      </Modal>
    </div>
  )
}
