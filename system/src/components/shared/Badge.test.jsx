import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Badge, incidentStatusVariant } from './Badge'

describe('Badge', () => {
  it('emphasizes statuses with bold semantic text instead of a colored box', () => {
    const { getByText, rerender } = render(<Badge variant="critical">critical</Badge>)
    const critical = getByText('critical')

    expect(critical.className).toContain('text-error')
    expect(critical.className).toContain('font-bold')
    expect(critical.className).not.toMatch(/(?:^|\s)(?:bg-|border)/)

    rerender(<Badge variant="resolved">resolved</Badge>)
    expect(getByText('resolved').className).toContain('text-success')
  })

  it('keeps incident status colors semantically distinct', () => {
    expect(incidentStatusVariant('awaiting_approval')).toBe('warning')
    expect(incidentStatusVariant('acknowledged')).toBe('acknowledged')
    expect(incidentStatusVariant('resolved')).toBe('resolved')
    expect(incidentStatusVariant('cancelled')).toBe('offline')
    expect(incidentStatusVariant('active')).toBe('critical')

    const { getByText } = render(<Badge variant={incidentStatusVariant('acknowledged')}>acknowledged</Badge>)
    expect(getByText('acknowledged').className).toContain('text-secondary')
  })
})
