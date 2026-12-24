import { useEffect } from 'react'
import { AlertTriangle, CheckCircle2, Info, X } from 'lucide-react'
import type { ConfirmOptions } from '../types'

export function ConfirmModal({
  options,
  onResolve,
}: {
  options: ConfirmOptions | null
  onResolve: (ok: boolean) => void
}) {
  useEffect(() => {
    if (!options) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onResolve(false)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [options, onResolve])

  if (!options) return null
  const confirmClass = options.tone === 'primary' ? 'btn-primary' : 'btn-danger'

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="modal-title"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onResolve(false)
      }}
      data-testid="modal"
    >
      <div className="modal-card">
        <div className="modal-icon" aria-hidden="true">
          <AlertTriangle size={22} />
        </div>
        <h3 id="modal-title" data-testid="modal-title">
          {options.title}
        </h3>
        <div className="modal-message" data-testid="modal-message">
          {options.message}
        </div>
        <div className="modal-actions">
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => onResolve(false)}
            data-testid="modal-cancel"
          >
            {options.cancelLabel ?? 'Batal'}
          </button>
          <button
            type="button"
            className={`btn ${confirmClass}`}
            onClick={() => onResolve(true)}
            autoFocus
            data-testid="modal-confirm"
          >
            {options.confirmLabel ?? 'Lanjutkan'}
          </button>
        </div>
      </div>
    </div>
  )
}

export interface ToastMessage {
  id: number
  text: string
  type: 'success' | 'error' | 'info'
}

export function Toast({ toast, onClose }: { toast: ToastMessage | null; onClose: () => void }) {
  useEffect(() => {
    if (!toast) return
    const t = window.setTimeout(onClose, toast.type === 'error' ? 6500 : 3800)
    return () => window.clearTimeout(t)
  }, [toast, onClose])

  if (!toast) return null
  const Icon = toast.type === 'success' ? CheckCircle2 : toast.type === 'error' ? AlertTriangle : Info
  return (
    <div
      className={`toast toast-${toast.type}`}
      role="status"
      onClick={onClose}
      data-testid="toast"
    >
      <Icon size={17} aria-hidden="true" />
      <span>{toast.text}</span>
      <button type="button" className="toast-close" aria-label="Tutup notifikasi">
        <X size={15} />
      </button>
    </div>
  )
}
