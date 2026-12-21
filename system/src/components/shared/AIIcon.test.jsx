import { render } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { AIIcon } from './AIIcon'

describe('AIIcon', () => {
  it('renders an SVG with default size and custom className', () => {
    const { container } = render(<AIIcon className="text-primary" size={24} />)
    const svg = container.querySelector('svg')
    expect(svg).toBeTruthy()
    expect(svg.getAttribute('width')).toBe('24')
    expect(svg.getAttribute('height')).toBe('24')
    expect(svg.getAttribute('class')).toContain('text-primary')
    expect(svg.getAttribute('aria-hidden')).toBe('true')
  })
})
