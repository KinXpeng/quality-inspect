import { useEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

interface ModalProps {
  open: boolean
  onClose?: () => void
  children: ReactNode
}

/**
 * Portal-based modal overlay.
 * Renders at document.body level so it always covers the full viewport,
 * regardless of CSS transforms/animations on ancestor elements.
 */
export default function Modal({ open, onClose, children }: ModalProps) {
  const elRef = useRef<HTMLDivElement | null>(null)

  // Create a persistent div for the portal (avoids re-create on every render)
  useEffect(() => {
    const div = document.createElement('div')
    div.className = 'modal-portal'
    document.body.appendChild(div)
    elRef.current = div
    return () => {
      document.body.removeChild(div)
      elRef.current = null
    }
  }, [])

  if (!open || !elRef.current) return null

  return createPortal(
    <div
      className="fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4"
      onClick={(e) => {
        if (e.target === e.currentTarget && onClose) onClose()
      }}
    >
      {children}
    </div>,
    elRef.current
  )
}
