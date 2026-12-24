import { useMemo, useState } from 'react'
import { Ban, Check, Search } from 'lucide-react'
import type { Client, Snapshot } from '../types'
import { Chip, Empty, Panel } from '../components/UI'

export interface DeviceActionTarget {
  mac?: string
  ip?: string
  name?: string
  alias?: string
}

export function DevicesSection({
  data,
  busy,
  onAction,
  compact = false,
}: {
  data: Snapshot
  busy: boolean
  onAction: (action: 'block' | 'allow', target: DeviceActionTarget) => void
  compact?: boolean
}) {
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState<'all' | 'online' | 'blocked'>('all')

  const clients = data.clients ?? []
  const onlineCount = clients.filter((c) => c.online).length
  const blockedCount = clients.filter((c) => c.blocked).length
  const mode = data.macfilter?.mode === 'whitelist' ? 'whitelist' : 'blacklist'

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase()
    const sorted = clients
      .slice()
      .sort(
        (a, b) =>
          Number(b.online) - Number(a.online) ||
          String(a.name || '').localeCompare(String(b.name || ''), 'id'),
      )
    return sorted.filter((c) => {
      if (filter === 'online' && !c.online) return false
      if (filter === 'blocked' && !c.blocked) return false
      if (!q) return true
      return [c.name, c.ip, c.mac, c.connection, c.device_type].some((v) =>
        String(v || '').toLowerCase().includes(q),
      )
    })
  }, [clients, search, filter])

  const tools = (
    <>
      <div className="search-box">
        <Search size={15} aria-hidden="true" />
        <input
          className="input input-sm"
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="Cari nama / IP / MAC"
          aria-label="Cari perangkat"
          data-testid="client-search"
        />
      </div>
      <span className="chip" data-testid="client-count">
        {onlineCount}/{clients.length} online
      </span>
    </>
  )

  return (
    <Panel
      title="Perangkat Terhubung"
      subtitle="Blokir atau izinkan akses internet per perangkat lewat MAC filter router"
      tools={tools}
      testId="panel-clients"
      className={compact ? 'panel-compact' : ''}
    >
      <div className="filter-tabs" role="group" aria-label="Filter perangkat">
        <button
          type="button"
          className={filter === 'all' ? 'active' : ''}
          onClick={() => setFilter('all')}
        >
          Semua ({clients.length})
        </button>
        <button
          type="button"
          className={filter === 'online' ? 'active' : ''}
          onClick={() => setFilter('online')}
        >
          Online ({onlineCount})
        </button>
        <button
          type="button"
          className={filter === 'blocked' ? 'active' : ''}
          onClick={() => setFilter('blocked')}
        >
          Diblokir ({blockedCount})
        </button>
      </div>

      <div className="table-wrap">
        <table className="data-table" id="clients-table">
          <thead>
            <tr>
              <th>Perangkat</th>
              <th>IP</th>
              <th>MAC</th>
              <th>Koneksi</th>
              <th>Status</th>
              <th className="right">Aksi</th>
            </tr>
          </thead>
          <tbody data-testid="clients-tbody">
            {!rows.length ? (
              <tr>
                <td colSpan={6}>
                  <Empty>
                    {!clients.length
                      ? data.errors?.clients
                        ? `Daftar perangkat tidak tersedia: ${data.errors.clients}`
                        : 'Tidak ada perangkat yang terdeteksi.'
                      : 'Tidak ada perangkat yang cocok dengan pencarian / filter.'}
                  </Empty>
                </td>
              </tr>
            ) : (
              rows.map((c) => <ClientRow key={c.mac || `${c.name}-${c.ip}`} c={c} mode={mode} busy={busy} onAction={onAction} />)
            )}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}

function ClientRow({
  c,
  mode,
  busy,
  onAction,
}: {
  c: Client
  mode: 'blacklist' | 'whitelist'
  busy: boolean
  onAction: (action: 'block' | 'allow', target: DeviceActionTarget) => void
}) {
  const action: 'block' | 'allow' =
    mode === 'whitelist' ? (c.in_filter ? 'block' : 'allow') : c.in_filter ? 'allow' : 'block'
  const label = action === 'block' ? 'Blokir' : 'Izinkan'
  const Icon = action === 'block' ? Ban : Check

  return (
    <tr data-testid="client-row">
      <td>
        <div className="cell-main">{c.name || c.mac || 'Tanpa nama'}</div>
        {(c.device_type || c.os || c.brand) && (
          <div className="cell-sub">{[c.device_type, c.os || c.brand].filter(Boolean).join(' · ')}</div>
        )}
      </td>
      <td className="mono">{c.ip || '—'}</td>
      <td className="cell-mac">{c.mac || '—'}</td>
      <td>
        <div className="badge-row">{c.connection ? <Chip tone="blue">{c.connection}</Chip> : <span className="muted">—</span>}</div>
        {c.connected_time && <div className="cell-sub">{c.connected_time}</div>}
      </td>
      <td>
        <div className="badge-row">
          <Chip tone={c.online ? 'green' : 'red'}>{c.online ? 'Online' : 'Offline'}</Chip>
          {c.blocked && <Chip tone="red">Diblokir</Chip>}
        </div>
      </td>
      <td className="right">
        <button
          type="button"
          className={`btn btn-sm ${action === 'block' ? 'btn-danger' : 'btn-success'}`}
          data-action={action}
          data-mac={c.mac || ''}
          data-ip={c.ip || ''}
          data-name={c.name || ''}
          disabled={!c.mac || busy}
          title={`${label} ${c.name || c.mac || 'perangkat'}`}
          onClick={() => onAction(action, { mac: c.mac, ip: c.ip, name: c.name })}
        >
          <Icon size={14} aria-hidden="true" />
          {label}
        </button>
      </td>
    </tr>
  )
}
