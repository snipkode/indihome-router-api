import { useState } from 'react'
import { ArrowRight, Ban, ShieldCheck } from 'lucide-react'
import type { Alert, NotificationConfig, Snapshot, ViewId } from '../types'
import { Chip, Empty, Panel, Warning } from '../components/UI'
import { SummaryCards } from '../components/SummaryCards'
import { WanSection } from '../sections/WanSection'
import { OpticalSection } from '../sections/OpticalSection'
import { DevicesSection, type DeviceActionTarget } from '../sections/DevicesSection'
import {
  MacFilterSection,
  type EntryDataset,
  type MacFilterAction,
} from '../sections/MacFilterSection'
import { WiFiSection } from '../sections/WiFiSection'
import { SystemSection } from '../sections/SystemSection'

export interface ViewActions {
  busy: boolean
  onDeviceAction: (action: 'block' | 'allow', target: DeviceActionTarget) => void
  onMacFilterAction: (action: MacFilterAction, ds?: EntryDataset) => void
  onManualAction: (action: 'block' | 'allow' | 'invalid', mac: string, alias: string) => void
  onNavigate: (v: ViewId) => void
}

export function OverviewPage({
  data,
  actions,
  alerts,
}: {
  data: Snapshot
  actions: ViewActions
  alerts: Alert[]
}) {
  const clients = data.clients ?? []
  const blocked = clients.filter((c) => c.blocked)
  const mf = data.macfilter
  const preview = clients.slice().sort((a, b) => Number(b.blocked) - Number(a.blocked)).slice(0, 5)

  return (
    <div className="view-stack">
      <SummaryCards data={data} />
      <div className="grid-2">
        <WanSection data={data} />
        <OpticalSection data={data} />
      </div>
      <div className="grid-2">
        <Panel
          title="Perangkat Terbaru"
          subtitle={`${clients.length} perangkat dikenali · ${blocked.length} diblokir`}
          tools={
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => actions.onNavigate('devices')}
            >
              Kelola perangkat <ArrowRight size={14} />
            </button>
          }
        >
          {!preview.length ? (
            <Empty>Belum ada perangkat yang terdeteksi.</Empty>
          ) : (
            <div className="quick-list">
              {preview.map((c) => (
                <div className="quick-row" key={c.mac || `${c.name}-${c.ip}`}>
                  <div className="quick-info">
                    <div className="cell-main">{c.name || c.mac || 'Tanpa nama'}</div>
                    <div className="cell-sub mono">{c.ip || '—'}</div>
                  </div>
                  <div className="badge-row">
                    <Chip tone={c.online ? 'green' : 'red'}>{c.online ? 'Online' : 'Offline'}</Chip>
                    {c.blocked && <Chip tone="red">Diblokir</Chip>}
                  </div>
                </div>
              ))}
            </div>
          )}
        </Panel>

        <Panel
          title="Status MAC Filter"
          subtitle="Kontrol akses internet berbasis alamat MAC"
          tools={
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => actions.onNavigate('macfilter')}
            >
              Kelola filter <ArrowRight size={14} />
            </button>
          }
        >
          {!mf ? (
            <Empty>Data MAC filter tidak tersedia.</Empty>
          ) : (
            <div className="quick-filter">
              <div className="quick-filter-head">
                <div className="quick-filter-icon">
                  <ShieldCheck size={22} />
                </div>
                <div>
                  <div className="cell-main">
                    {mf.enabled ? 'Filter aktif' : 'Filter nonaktif'}
                  </div>
                  <div className="cell-sub">
                    Mode {mf.mode === 'whitelist' ? 'whitelist' : 'blacklist'} ·{' '}
                    {mf.entries.length} entri
                  </div>
                </div>
              </div>
              <p className="muted small">
                {mf.mode === 'whitelist'
                  ? 'Hanya perangkat dalam daftar izin yang bisa mengakses internet saat filter aktif.'
                  : 'Perangkat dalam daftar blokir tidak bisa mengakses internet saat filter aktif.'}
              </p>
              {!mf.enabled && (
                <Warning>Filter sedang nonaktif; daftar belum berpengaruh.</Warning>
              )}
              {blocked.length > 0 && mf.enabled && mf.mode === 'blacklist' && (
                <div className="cell-sub blocked-summary">
                  <Ban size={14} /> {blocked.length} perangkat sedang diblokir
                </div>
              )}
            </div>
          )}
        </Panel>
      </div>

      <div className="grid-2">
        <Panel title="Peringatan" subtitle="Kondisi yang perlu perhatian">
          {!alerts.length ? (
            <Empty>Tidak ada peringatan saat ini.</Empty>
          ) : (
            <div className="quick-list">
              {alerts.map((a, i) => (
                <div className="quick-row" key={`${a.type}-${i}`}>
                  <div className="quick-info">
                    <div className="cell-main">{a.message}</div>
                    <div className="cell-sub mono">{a.at}</div>
                  </div>
                  <Chip tone="amber">{a.type}</Chip>
                </div>
              ))}
            </div>
          )}
        </Panel>

        <Panel title="Ekspor Data" subtitle="Unduh data terbaru">
          <p className="muted small">
            Unduh daftar perangkat terhubung dalam format CSV.
          </p>
          <a className="btn btn-ghost btn-sm" href="/api/v1/export?resource=clients" download>
            Unduh CSV perangkat
          </a>
        </Panel>
      </div>
    </div>
  )
}

export function DevicesPage({ data, actions }: { data: Snapshot; actions: ViewActions }) {
  const mf = data.macfilter
  return (
    <div className="view-stack">
      {mf?.mode === 'whitelist' && (
        <Warning>
          Mode whitelist aktif: tombol pada perangkat yang <strong>belum</strong> ada di daftar izin
          adalah <strong>Izinkan</strong>, sedangkan perangkat yang sudah terdaftar tombolnya{' '}
          <strong>Blokir</strong>.
        </Warning>
      )}
      <DevicesSection data={data} busy={actions.busy} onAction={actions.onDeviceAction} />
    </div>
  )
}

export function MacFilterPage({ data, actions }: { data: Snapshot; actions: ViewActions }) {
  return (
    <div className="view-stack">
      <MacFilterSection
        data={data}
        busy={actions.busy}
        onAction={actions.onMacFilterAction}
        onManual={actions.onManualAction}
      />
      <Panel title="Panduan Mode" subtitle="Perbedaan perilaku blacklist dan whitelist">
        <div className="guide-grid">
          <div className="guide-card">
            <Chip tone="amber">Blacklist (Mode 0)</Chip>
            <p>
              Semua perangkat bebas mengakses internet, kecuali MAC yang ada di daftar blokir.
              Disarankan untuk penggunaan sehari-hari.
            </p>
          </div>
          <div className="guide-card">
            <Chip tone="purple">Whitelist (Mode 1)</Chip>
            <p>
              Hanya MAC yang ada di daftar izin yang boleh mengakses internet. Berisiko mengunci
              perangkat lain, termasuk perangkat yang sedang Anda pakai.
            </p>
          </div>
        </div>
        <p className="muted small guide-foot">
          Perubahan diterapkan lewat CGI MAC filter router dan diverifikasi ulang. Blokir memutus
          akses internet lewat router, bukan koneksi Wi-Fi itu sendiri. Perangkat dengan MAC
          acak/private perlu dicek ulang setelah terhubung.
        </p>
      </Panel>
    </div>
  )
}

export function WANPage({ data }: { data: Snapshot }) {
  return (
    <div className="view-stack">
      <WanSection data={data} />
    </div>
  )
}

export function OpticalPage({ data }: { data: Snapshot }) {
  return (
    <div className="view-stack">
      <OpticalSection data={data} />
    </div>
  )
}

export function WiFiPage({ data }: { data: Snapshot }) {
  return (
    <div className="view-stack">
      <WiFiSection data={data} />
    </div>
  )
}

export function SystemPage({ data }: { data: Snapshot }) {
  const ont = data.ont
  return (
    <div className="view-stack">
      {ont && (
        <div className={`alert ${ont.online ? 'alert-ok' : 'alert-error'}`}>
          <span>
            <strong>Status PON {ont.status || '—'}</strong>
            {ont.pon_mode ? ` (${ont.pon_mode.toUpperCase()})` : ''} —{' '}
            {ont.online ? 'ONU terdaftar di OLT (online).' : 'ONU belum terdaftar di OLT (offline).'}
          </span>
        </div>
      )}
      <SystemSection data={data} />
    </div>
  )
}

export function NotificationsPage({
  config,
  loading,
  busy,
  onSave,
  onTest,
}: {
  config: NotificationConfig | null
  loading: boolean
  busy: boolean
  onSave: (cfg: NotificationConfig) => void
  onTest: () => void
}) {
  const [enabled, setEnabled] = useState(config?.enabled ?? false)
  const [url, setUrl] = useState(config?.webhook_url ?? '')
  const [events, setEvents] = useState<string[]>(config?.events ?? ['new_device', 'wan_down', 'optical_low'])
  const [quietStart, setQuietStart] = useState(config?.quiet_start ?? '')
  const [quietEnd, setQuietEnd] = useState(config?.quiet_end ?? '')

  if (loading) {
    return (
      <div className="loading-view" data-testid="loading-view">
        <div className="spinner" />
        <p className="muted">Memuat konfigurasi notifikasi…</p>
      </div>
    )
  }

  const toggleEvent = (name: string) => {
    setEvents((prev) =>
      prev.includes(name) ? prev.filter((e) => e !== name) : [...prev, name],
    )
  }

  return (
    <div className="view-stack">
      <Panel title="Notifikasi Webhook" subtitle="Kirim peringatan ke URL eksternal">
        <div className="quick-list">
          <label className="quick-row">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
            />
            <span>Aktifkan notifikasi</span>
          </label>
          <label>
            <div className="cell-sub">URL webhook</div>
            <input
              type="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://example.com/webhook"
              style={{ width: '100%' }}
            />
          </label>
          <div>
            <div className="cell-sub">Event</div>
            {['new_device', 'wan_down', 'optical_low'].map((name) => (
              <label key={name} className="quick-row">
                <input
                  type="checkbox"
                  checked={events.includes(name)}
                  onChange={() => toggleEvent(name)}
                />
                <span>{name}</span>
              </label>
            ))}
          </div>
          <div className="grid-2">
            <label>
              <div className="cell-sub">Quiet start (HH:MM)</div>
              <input
                type="text"
                value={quietStart}
                onChange={(e) => setQuietStart(e.target.value)}
                placeholder="22:00"
              />
            </label>
            <label>
              <div className="cell-sub">Quiet end (HH:MM)</div>
              <input
                type="text"
                value={quietEnd}
                onChange={(e) => setQuietEnd(e.target.value)}
                placeholder="06:00"
              />
            </label>
          </div>
          <div className="badge-row">
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={busy}
              onClick={() =>
                onSave({
                  enabled,
                  webhook_url: url,
                  events,
                  quiet_start: quietStart,
                  quiet_end: quietEnd,
                })
              }
            >
              Simpan
            </button>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              disabled={busy || !enabled}
              onClick={onTest}
            >
              Tes notifikasi
            </button>
          </div>
        </div>
      </Panel>
    </div>
  )
}
