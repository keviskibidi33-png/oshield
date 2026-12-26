import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { Modal } from './Modal'

describe('Modal', () => {
  it('closes on Escape and stops the event from closing its parent drawer', () => {
    const onClose = vi.fn()
    const parentKeyHandler = vi.fn()
    document.addEventListener('keydown', parentKeyHandler)

    render(
      <Modal open onClose={onClose} title="Approval">
        <p>Review action</p>
      </Modal>
    )

    fireEvent.keyDown(document, { key: 'Escape' })

    expect(screen.getByText('Review action')).toBeInTheDocument()
    expect(onClose).toHaveBeenCalledOnce()
    expect(parentKeyHandler).not.toHaveBeenCalled()

    document.removeEventListener('keydown', parentKeyHandler)
  })

  it('supports a wide modal for reports', () => {
    render(
      <Modal open onClose={() => {}} title="Report" size="2xl">
        <p>Full report</p>
      </Modal>
    )

    expect(screen.getByRole('dialog')).toHaveClass('max-w-6xl')
  })
})
