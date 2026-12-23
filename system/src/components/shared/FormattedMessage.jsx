import { sanitizeSensitiveText } from '../../lib/sanitize'

function renderInline(text, inheritColor = false) {
  const parts = String(text || '').split(/(\*\*[^*]+\*\*|`[^`]+`)/g)
  return parts.filter(Boolean).map((part, index) => {
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return <strong key={index} className="font-semibold">{part.slice(2, -2)}</strong>
    }
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code key={index} className={`rounded px-1 py-0.5 font-mono text-[0.9em] ${inheritColor ? 'bg-black/15' : 'bg-surface-container-high text-on-surface'}`}>
          {part.slice(1, -1)}
        </code>
      )
    }
    return part
  })
}

function splitLongParagraph(text) {
  if (text.length <= 320) return [{ type: 'paragraph', text }]
  const sentences = String(text).match(/[^.!?]+[.!?]+(?:\s+|$)|[^.!?]+$/g)
  if (!sentences || sentences.length <= 1) return [{ type: 'paragraph', text }]
  const blocks = []
  let current = ''
  let count = 0
  for (const sentence of sentences) {
    const clean = sentence.trim()
    if (!clean) continue
    current = current ? `${current} ${clean}` : clean
    count += 1
    if (count >= 2) {
      blocks.push({ type: 'paragraph', text: current })
      current = ''
      count = 0
    }
  }
  if (current) blocks.push({ type: 'paragraph', text: current })
  return blocks
}

function parseBlocks(text) {
  const lines = String(text || '').replace(/\r\n/g, '\n').split('\n')
  const blocks = []
  let paragraph = []
  let list = null

  const flushParagraph = () => {
    if (paragraph.length === 0) return
    const joined = paragraph.join(' ').trim()
    if (joined) blocks.push(...splitLongParagraph(joined))
    paragraph = []
  }
  const flushList = () => {
    if (list && list.items.length > 0) blocks.push(list)
    list = null
  }

  for (const rawLine of lines) {
    const line = rawLine.trim()
    if (!line) {
      flushParagraph()
      flushList()
      continue
    }
    const heading = line.match(/^#{1,4}\s+(.+)$/)
    if (heading) {
      flushParagraph()
      flushList()
      blocks.push({ type: 'heading', text: heading[1].trim() })
      continue
    }
    const bullet = line.match(/^[-*•]\s+(.+)$/)
    if (bullet) {
      flushParagraph()
      if (!list || list.type !== 'ul') {
        flushList()
        list = { type: 'ul', items: [] }
      }
      list.items.push(bullet[1].trim())
      continue
    }
    const numbered = line.match(/^\d+[.)]\s+(.+)$/)
    if (numbered) {
      flushParagraph()
      if (!list || list.type !== 'ol') {
        flushList()
        list = { type: 'ol', items: [] }
      }
      list.items.push(numbered[1].trim())
      continue
    }
    flushList()
    const onlyBold = line.match(/^\*\*([^*]+)\*\*:?$/)
    if (onlyBold) {
      flushParagraph()
      blocks.push({ type: 'heading', text: onlyBold[1].replace(/:$/, '').trim() })
      continue
    }
    paragraph.push(line)
  }
  flushParagraph()
  flushList()
  return blocks
}

export function FormattedMessage({ text, className = '', inheritColor = false }) {
  const clean = sanitizeSensitiveText(text || '')
  const blocks = parseBlocks(clean)
  if (blocks.length === 0) return null
  const headingColor = inheritColor ? 'text-current opacity-90' : 'text-primary'
  const listMarker = inheritColor ? 'marker:text-current' : 'marker:text-primary'
  return (
    <div className={`chat-formatted space-y-2.5 ${inheritColor ? 'text-current' : ''} ${className}`}>
      {blocks.map((block, index) => {
        if (block.type === 'heading') {
          return (
            <h4 key={index} className={`pt-1 text-[11px] font-bold uppercase tracking-[.12em] first:pt-0 ${headingColor}`}>
              {renderInline(block.text, inheritColor)}
            </h4>
          )
        }
        if (block.type === 'ul') {
          return (
            <ul key={index} className={`list-disc space-y-1 pl-4 ${listMarker}`}>
              {block.items.map((item, itemIndex) => (
                <li key={itemIndex} className="text-xs leading-5 md:text-sm">{renderInline(item, inheritColor)}</li>
              ))}
            </ul>
          )
        }
        if (block.type === 'ol') {
          return (
            <ol key={index} className={`list-decimal space-y-1 pl-4 marker:font-semibold ${listMarker}`}>
              {block.items.map((item, itemIndex) => (
                <li key={itemIndex} className="text-xs leading-5 md:text-sm">{renderInline(item, inheritColor)}</li>
              ))}
            </ol>
          )
        }
        return (
          <p key={index} className="whitespace-pre-wrap text-xs leading-5 md:text-sm md:leading-relaxed">
            {renderInline(block.text, inheritColor)}
          </p>
        )
      })}
    </div>
  )
}
