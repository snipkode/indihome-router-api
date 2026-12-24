import type { Snapshot, WANConnection } from '../types'
import { fmtDuration, isNum, wanIsConnected, wanStatusLabel } from '../format'
import { Chip, Empty, KV, Panel } from '../components/UI'

export function WanSection({ data }: { data: Snapshot }) {
  const list = data.wan ?? []
  return (
    <Panel
      title="Koneksi Internet (WAN)"
      subtitle="Status PPPoE / IP dari router"
      badge={<span className="chip" data-testid="wan-count">{list.length} koneksi</span>}
      testId="panel-wan"
    >
      <div className="stack" data-testid="wan-list">
        {!list.length ? (
          <Empty>
            {data.errors?.wan
              ? `Data WAN tidak tersedia: ${data.errors.wan}`
              : 'Tidak ada koneksi WAN yang dilaporkan router.'}
          </Empty>
        ) : (
          list.map((w, i) => <WanCard key={`${w.name || w.type}-${i}`} w={w} />)
        )}
      </div>
    </Panel>
  )
}

export function WanCard({ w }: { w: WANConnection }) {
  const up = wanIsConnected(w)
  const statusText = wanStatusLabel(w)
  const tone = up ? 'green' : /disconnect/i.test(String(w.status || '')) ? 'red' : 'amber'
  const fields: { label: string; value: string; mono?: boolean }[] = []
  const add = (label: string, value: unknown, mono = false) => {
    if (value === null || value === undefined) return
    const s = String(value).trim()
    if (!s || s === '--') return
    fields.push({ label, value: s, mono })
  }
  const ips = w.addresses?.length ? w.addresses.join(', ') : w.ip_address
  add('Alamat IP', ips, true)
  add('Gateway', w.gateway, true)
  add('DNS', w.dns, true)
  add('Username PPPoE', w.username, true)
  add('VLAN', isNum(w.vlan) ? String(w.vlan) : '', true)
  add('MTU', isNum(w.mtu) ? String(w.mtu) : '', true)
  add('Uptime', isNum(w.uptime_seconds) ? fmtDuration(w.uptime_seconds) : '')
  add('NAT', w.nat)
  add('Mode', w.mode)
  add('BRAS', w.bras, true)
  add('Session ID', w.session_id, true)
  add('MAC', w.mac, true)
  if (w.last_error && w.last_error !== '0') add('Error terakhir', w.last_error)

  return (
    <div className="wan-card">
      <div className="wan-top">
        {w.service && (
          <Chip tone={w.service === 'INTERNET' ? 'green' : w.service === 'VOICE' ? 'purple' : 'blue'}>
            {w.service}
          </Chip>
        )}
        <Chip tone="blue">{w.type || 'WAN'}</Chip>
        <Chip tone={tone}>{statusText}</Chip>
        {w.name && <span className="wan-name mono">{w.name}</span>}
      </div>
      {fields.length ? (
        <div className="wan-grid">
          {fields.map((f) => (
            <KV key={f.label} label={f.label} value={f.value} mono={f.mono} />
          ))}
        </div>
      ) : w.raw?.length ? (
        <div className="muted small">
          Format koneksi belum dikenali: {w.raw.slice(0, 16).join(' | ')}
          {w.raw.length > 16 ? ' …' : ''}
        </div>
      ) : null}
    </div>
  )
}
