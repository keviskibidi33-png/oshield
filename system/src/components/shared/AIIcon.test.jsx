import { render } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { AIIcon } from './AIIcon'

describe('AIIcon', () => {
  it('renders the original shield-network glyph with its public size and class API', () => {
    const { container } = render(<AIIcon className="text-primary" size={24} />)
    const svg = container.querySelector('svg')
    expect(svg).toBeTruthy()
    expect(svg.getAttribute('width')).toBe('24')
    expect(svg.getAttribute('height')).toBe('24')
    expect(svg.getAttribute('class')).toContain('text-primary')
    expect(svg.getAttribute('aria-hidden')).toBe('true')
    expect(svg.querySelector('path')?.getAttribute('d')).toContain('L19.25 6.6')
    expect(svg.querySelectorAll('circle')).toHaveLength(5)
  })

  it('preserves an explicit accessible SVG setting', () => {
    const { container } = render(<AIIcon aria-hidden={false} />)
    expect(container.querySelector('svg')?.getAttribute('aria-hidden')).toBe('false')
  })
})
