import { useState } from 'react'
import { Modal } from './Modal'
import { useI18n } from '../../contexts/I18nContext'
import { getApiBase } from '../../lib/api'
import { copyToClipboard } from '../../lib/clipboard'

export function DeployAgentModal({ open, onClose }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState('')
  const [mode, setMode] = useState('docker')

  const serverOrigin = getApiBase().startsWith('http')
    ? getApiBase().replace(/\/v1$/, '')
    : window.location.origin

  const command = `OZY_CLIENT_TOKEN="<NODE_TOKEN>" OZY_SERVER_URL="${serverOrigin}" sudo -E bash install.sh --mode ${mode}`

  const handleCopy = async () => {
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
    <Modal open={open} onClose={onClose} title={t('nav.deployNode')}>
      <div className="space-y-4">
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

        <div className="bg-surface-container-low border border-outline-variant rounded-xl p-3 font-mono text-xs text-on-surface break-all">
          {command}
        </div>

        {copyError && <p className="text-xs text-error">{copyError}</p>}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={handleCopy}
            className="px-4 py-2 rounded-xl bg-primary text-on-primary text-xs font-semibold flex items-center gap-1.5"
          >
            <span className="material-symbols-outlined text-[16px]">content_copy</span>
            {copied ? t('common.copied') : t('common.copy')}
          </button>
        </div>
      </div>
    </Modal>
  )
}
