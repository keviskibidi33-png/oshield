import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, it, expect } from 'vitest'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const systemRoot = path.resolve(__dirname, '../../..')
const srcDir = path.join(systemRoot, 'src')
const indexHtmlPath = path.join(systemRoot, 'index.html')

// Matches Unicode emoji / pictographic / dingbat / flag characters
const EMOJI_REGEX = /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\u{FE0F}]/u

function walkFiles(dir) {
  const results = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const fullPath = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      results.push(...walkFiles(fullPath))
    } else if (/\.(js|jsx|ts|tsx|css|json|html)$/i.test(entry.name)) {
      results.push(fullPath)
    }
  }
  return results
}

describe('Zero Emoji & Legacy AI Icon Policy', () => {
  it('contains no Unicode emojis or smart_toy in system/src/** and system/index.html', () => {
    const files = [...walkFiles(srcDir), indexHtmlPath]
    const violations = []

    for (const file of files) {
      if (file.endsWith('ZeroEmojiPolicy.test.js')) continue
      const content = fs.readFileSync(file, 'utf8')
      const lines = content.split(/\r?\n/)
      lines.forEach((line, idx) => {
        if (EMOJI_REGEX.test(line)) {
          violations.push(`${path.relative(systemRoot, file)}:${idx + 1}: Unicode emoji detected`)
        }
        if (line.includes('smart_toy')) {
          violations.push(`${path.relative(systemRoot, file)}:${idx + 1}: legacy smart_toy icon detected`)
        }
      })
    }

    expect(violations).toEqual([])
  })
})
