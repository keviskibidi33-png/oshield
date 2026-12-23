import { useEffect, useRef, useState } from 'react'
import { Modal } from './Modal'
import { useI18n } from '../../contexts/I18nContext'
import { api, getApiServerOrigin } from '../../lib/api'
import { copyToClipboard } from '../../lib/clipboard'

function shellQuote(value) {
  return `'${String(value).replace(/'/g, "'\\''")}'`
}

export function DeployAgentModal({ open, onClose }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState('')
  const [mode, setMode] = useState('docker')
  const [nodeId, setNodeId] = useState('vm100')
  const [token, setToken] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const isOpenRef = useRef(open)

  useEffect(() => {
    isOpenRef.current = open
    if (!open) {
      setToken('')
      setCopied(false)
      setCopyError('')
      setError('')
      setLoading(false)
    }
  }, [open])

  function closeModal() {
    setToken('')
    setCopied(false)
    setCopyError('')
    setError('')
    onClose?.()
  }

  const serverOrigin = getApiServerOrigin()

  async function generateToken() {
    const id = nodeId.trim()
    if (!id || loading) return
    setError('')
    setCopyError('')
    setCopied(false)
    setLoading(true)
    try {
      const res = await api.post(`/nodes/${encodeURIComponent(id)}/token`, {})
      if (isOpenRef.current) setToken(res.token || '')
    } catch (e) {
      if (isOpenRef.current) {
        setToken('')
        setError(e.message || t('deploy.tokenError'))
      }
    } finally {
      if (isOpenRef.current) setLoading(false)
    }
  }

  const command = token
    ? `curl -fsSL -H ${shellQuote(`Authorization: Bearer ${token}`)} ${shellQuote(`${serverOrigin}/v1/agent/install.sh`)} | OZY_CLIENT_TOKEN=${shellQuote(token)} OZY_SERVER_URL=${shellQuote(serverOrigin)} sudo -E bash -s -- --mode ${mode} --node ${shellQuote(nodeId.trim())} --server ${shellQuote(serverOrigin)}`
    : ''

  const handleCopy = async () => {
    if (!command) return
    setCopyError('')
    const ok = await copyToClipboard(command)
    if (!ok) {
      setCopyError(t('common.copyError'))
      return
    }
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <Modal open={open} onClose={closeModal} title={t('nav.deployNode')}>
      <div className="space-y-4">
        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-on-surface-variant" htmlFor="deploy-node-id">
            {t('deploy.nodeId')}
          </label>
          <div className="flex gap-2">
            <input
              id="deploy-node-id"
              type="text"
              value={nodeId}
              onChange={(e) => {
                setNodeId(e.target.value)
                setToken('')
              }}
              placeholder={t('deploy.nodeIdPlaceholder')}
              className="flex-1 min-h-[40px] px-3 py-2 rounded-xl bg-surface-container-low border border-outline-variant text-xs text-on-surface outline-none focus:border-primary font-mono"
            />
            <button
              type="button"
              disabled={loading || !nodeId.trim()}
              onClick={generateToken}
              className="min-h-[40px] px-3.5 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold disabled:opacity-50 inline-flex items-center gap-1.5"
            >
              <span className={`material-symbols-outlined text-[16px] ${loading ? 'animate-spin' : ''}`}>
                {loading ? 'progress_activity' : 'key'}
              </span>
              {loading ? t('deploy.generating') : t('deploy.generateToken')}
            </button>
          </div>
          <p className="text-[11px] text-on-surface-variant">{t('deploy.tokenOnce')}</p>
        </div>

        <div className="flex gap-2">
          {['docker', 'pve'].map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => setMode(m)}
              className={`px-3 py-1.5 rounded-lg text-xs font-semibold border ${
                mode === m
                  ? 'bg-primary text-on-primary border-primary'
                  : 'bg-surface-container text-on-surface-variant border-outline-variant'
              }`}
            >
              --mode {m}
            </button>
          ))}
        </div>

        {error && (
          <p className="text-xs text-error bg-error/10 border border-error/30 rounded-xl px-3 py-2">
            {error}
          </p>
        )}

        {command ? (
          <div className="bg-surface-container-low border border-outline-variant rounded-xl p-3 font-mono text-[11px] text-on-surface break-all leading-relaxed">
            {command}
          </div>
        ) : (
          <p className="text-xs text-on-surface-variant bg-surface-container-low border border-outline-variant rounded-xl px-3 py-2.5">
            {t('deploy.commandHint')}
          </p>
        )}

        {copyError && <p className="text-xs text-error">{copyError}</p>}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            disabled={!command}
            onClick={handleCopy}
            className="px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[16px]">content_copy</span>
            {copied ? t('common.copied') : t('common.copy')}
          </button>
        </div>
      </div>
    </Modal>
  )
}
