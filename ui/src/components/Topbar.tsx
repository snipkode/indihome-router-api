import { LogOut, Menu, RefreshCw } from 'lucide-react'
import { VIEW_META } from './Sidebar'
import type { Session, ViewId } from '../types'

export function Topbar({
  view,
  session,
  autoRefresh,
  loading,
  onToggleAutoRefresh,
  onRefresh,
  onLogout,
  onOpenMenu,
}: {
  view: ViewId
  session: Session | null
  autoRefresh: boolean
  loading: boolean
  onToggleAutoRefresh: (v: boolean) => void
  onRefresh: () => void
  onLogout: () => void
  onOpenMenu: () => void
}) {
  const meta = VIEW_META[view]
  const authenticated = Boolean(session?.authenticated)
  const statusText = authenticated ? (session?.demo ? 'Demo' : 'Terhubung') : 'Belum login'
  const statusTone = authenticated ? (session?.demo ? 'pill-warn' : 'pill-ok') : 'pill-muted'

  return (
    <header className="topbar">
      <div className="topbar-left">
        <button
          type="button"
          className="icon-btn menu-btn"
          onClick={onOpenMenu}
          aria-label="Buka menu"
        >
          <Menu size={20} />
        </button>
        <div>
          <h1 data-testid="page-title">{meta.title}</h1>
          <p className="muted small">{meta.subtitle}</p>
        </div>
      </div>

      <div className="topbar-right">
        {session?.demo && (
          <span className="pill pill-warn" data-testid="demo-badge">
            Mode Demo
          </span>
        )}
        <span className={`pill ${statusTone}`} data-testid="status-pill">
          <span className="dot" />
          <span data-testid="status-text">{statusText}</span>
        </span>
        {authenticated && (
          <>
            <label
              className="pill pill-muted auto-toggle"
              title="Muat ulang data otomatis setiap 15 detik"
              data-testid="auto-refresh-wrap"
            >
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => onToggleAutoRefresh(e.target.checked)}
                data-testid="auto-refresh"
              />
              <span>Auto</span>
            </label>
            <button
              type="button"
              className="btn btn-ghost btn-icon-label"
              onClick={onRefresh}
              disabled={loading}
              title="Muat ulang data"
              data-testid="refresh-btn"
            >
              <RefreshCw size={16} className={loading ? 'spin' : ''} />
              <span>Muat ulang</span>
            </button>
            {!session?.demo && (
              <button
                type="button"
                className="btn btn-ghost btn-icon-label"
                onClick={onLogout}
                title="Keluar dari sesi"
                data-testid="logout-btn"
              >
                <LogOut size={16} />
                <span>Keluar</span>
              </button>
            )}
          </>
        )}
      </div>
    </header>
  )
}
