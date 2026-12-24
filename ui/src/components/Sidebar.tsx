import {
  Activity,
  Bell,
  Cpu,
  Globe,
  LayoutDashboard,
  MonitorSmartphone,
  Router,
  ShieldCheck,
  Wifi,
  X,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import type { Session, Snapshot, ViewId } from '../types'
import { fmtTime } from '../format'

export interface NavItem {
  id: ViewId
  label: string
  icon: LucideIcon
  group: string
}

export const NAV_ITEMS: NavItem[] = [
  { id: 'overview', label: 'Ringkasan', icon: LayoutDashboard, group: 'Utama' },
  { id: 'devices', label: 'Perangkat', icon: MonitorSmartphone, group: 'Utama' },
  { id: 'macfilter', label: 'MAC Filter', icon: ShieldCheck, group: 'Keamanan' },
  { id: 'wan', label: 'Koneksi WAN', icon: Globe, group: 'Diagnostik' },
  { id: 'optical', label: 'Sinyal Optik', icon: Activity, group: 'Diagnostik' },
  { id: 'wifi', label: 'Wi-Fi', icon: Wifi, group: 'Diagnostik' },
  { id: 'system', label: 'Info Perangkat', icon: Cpu, group: 'Sistem' },
  { id: 'notifications', label: 'Notifikasi', icon: Bell, group: 'Sistem' },
]

export const VIEW_META: Record<ViewId, { title: string; subtitle: string }> = {
  overview: {
    title: 'Ringkasan',
    subtitle: 'Kondisi koneksi, sinyal optik, dan perangkat terhubung',
  },
  devices: {
    title: 'Perangkat Terhubung',
    subtitle: 'Blokir atau izinkan akses internet per perangkat lewat MAC filter router',
  },
  macfilter: {
    title: 'MAC Filter',
    subtitle: 'Kelola mode filter, daftar blokir/izin, dan entri MAC manual',
  },
  wan: {
    title: 'Koneksi Internet (WAN)',
    subtitle: 'Detail koneksi PPPoE / IP yang dilaporkan router',
  },
  optical: {
    title: 'Sinyal Optik',
    subtitle: 'Redaman fiber, modul optik, dan statistik PON',
  },
  wifi: {
    title: 'Wi-Fi',
    subtitle: 'SSID, counter trafik, dan klien nirkabel',
  },
  system: {
    title: 'Info Perangkat',
    subtitle: 'Perangkat keras, firmware, dan pemakaian sumber daya',
  },
  notifications: {
    title: 'Notifikasi',
    subtitle: 'Konfigurasi webhook dan peringatan',
  },
}

export function Sidebar({
  view,
  onSelect,
  session,
  data,
  open,
  onClose,
}: {
  view: ViewId
  onSelect: (v: ViewId) => void
  session: Session | null
  data: Snapshot | null
  open: boolean
  onClose: () => void
}) {
  const groups = ['Utama', 'Keamanan', 'Diagnostik', 'Sistem']
  const blocked = (data?.clients ?? []).filter((c) => c.blocked).length
  const mf = data?.macfilter
  const statusLabel = session?.authenticated
    ? session.demo
      ? 'Mode Demo'
      : 'Terhubung'
    : 'Belum login'
  const statusTone = session?.authenticated
    ? session.demo
      ? 'warn'
      : 'ok'
    : 'muted'

  return (
    <>
      <div
        className={`sidebar-overlay${open ? ' visible' : ''}`}
        onClick={onClose}
        aria-hidden="true"
      />
      <aside className={`sidebar${open ? ' open' : ''}`} aria-label="Navigasi utama">
        <div className="sidebar-brand">
          <div className="brand-logo" aria-hidden="true">
            <Router size={22} strokeWidth={2} />
          </div>
          <div className="brand-text">
            <strong>IndiHome Router</strong>
            <span className="mono" data-testid="sidebar-router-url">
              {session?.router_url || 'memuat…'}
            </span>
          </div>
          <button
            type="button"
            className="icon-btn sidebar-close"
            onClick={onClose}
            aria-label="Tutup menu"
          >
            <X size={18} />
          </button>
        </div>

        <nav className="sidebar-nav">
          {groups.map((group) => (
            <div className="nav-group" key={group}>
              <div className="nav-group-label">{group}</div>
              {NAV_ITEMS.filter((item) => item.group === group).map((item) => {
                const Icon = item.icon
                const active = view === item.id
                let badge = null
                if (item.id === 'devices' && blocked > 0) {
                  badge = <span className="nav-badge nav-badge-red">{blocked}</span>
                }
                if (item.id === 'macfilter' && mf) {
                  badge = (
                    <span
                      className={`nav-dot ${mf.enabled ? (mf.mode === 'whitelist' ? 'dot-purple' : 'dot-ok') : 'dot-muted'}`}
                      title={mf.enabled ? `Filter ${mf.mode} aktif` : 'Filter nonaktif'}
                    />
                  )
                }
                return (
                  <button
                    key={item.id}
                    type="button"
                    className={`nav-item${active ? ' active' : ''}`}
                    onClick={() => {
                      onSelect(item.id)
                      onClose()
                    }}
                    aria-current={active ? 'page' : undefined}
                    data-testid={`nav-${item.id}`}
                  >
                    <Icon size={18} strokeWidth={1.9} aria-hidden="true" />
                    <span>{item.label}</span>
                    {badge}
                  </button>
                )
              })}
            </div>
          ))}
        </nav>

        <div className="sidebar-footer">
          <div className="sidebar-status">
            <div className={`status-line status-${statusTone}`}>
              <span className="dot" />
              <span data-testid="sidebar-status-text">{statusLabel}</span>
              {session?.demo && <span className="chip chip-amber">Demo</span>}
            </div>
            <div className="sidebar-updated" data-testid="last-updated">
              {data?.sampled_at ? `Diperbarui ${fmtTime(data.sampled_at)}` : 'Belum ada data'}
            </div>
          </div>
          <p className="sidebar-note">
            Hanya aksi MAC filter yang mengubah konfigurasi router. Tidak ada reboot atau ubah WAN.
          </p>
        </div>
      </aside>
    </>
  )
}
