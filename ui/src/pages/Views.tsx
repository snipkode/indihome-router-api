import { ArrowRight, Ban, ShieldCheck } from 'lucide-react'
import type { Snapshot, ViewId } from '../types'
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

export function OverviewPage({ data, actions }: { data: Snapshot; actions: ViewActions }) {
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
