import type { Snapshot } from '../types'
import { extractPercent, fmtDuration } from '../format'
import { Empty, KV, Meter, Panel } from '../components/UI'

export function SystemSection({ data }: { data: Snapshot }) {
  const dev = data.device
  const rec = dev?.records?.[0] ?? {}
  const info: { label: string; value: string; mono?: boolean }[] = []
  const add = (label: string, value: unknown, mono = false) => {
    if (value === null || value === undefined || String(value).trim() === '') return
    info.push({ label, value: String(value), mono })
  }
  add('Model', rec.model)
  add('Serial Number', rec.serial, true)
  add('Vendor', rec.vendor)
  add('Hardware', rec.hardware, true)
  add('Firmware', rec.firmware, true)
  add('Release', rec.release, true)
  add('MAC', rec.mac, true)
  add('Alias', rec.alias)
  add('Deskripsi', rec.description)

  const cpuPct = extractPercent(dev?.cpu_used)
  const memPct = extractPercent(dev?.memory_used)
  const resources = dev
    ? [
        { label: 'Uptime', value: fmtDuration(dev.uptime_seconds), pct: null },
        ...(dev.cpu_used ? [{ label: 'Penggunaan CPU', value: dev.cpu_used, pct: cpuPct }] : []),
        ...(dev.memory_used
          ? [{ label: 'Penggunaan Memori', value: dev.memory_used, pct: memPct }]
          : []),
      ]
    : []

  return (
    <Panel
      title="Info Perangkat"
      subtitle="Perangkat keras, firmware, dan pemakaian sumber daya"
      testId="panel-device"
    >
      <div data-testid="device-body">
        {!dev ? (
          <Empty>
            {data.errors?.device
              ? `Data perangkat tidak tersedia: ${data.errors.device}`
              : 'Data perangkat tidak tersedia di firmware ini.'}
          </Empty>
        ) : (
          <>
            {info.length > 0 && (
              <div className="info-grid">
                {info.map((i) => (
                  <KV key={i.label} label={i.label} value={i.value} mono={i.mono} />
                ))}
              </div>
            )}
            {resources.length > 0 && (
              <div className="res-grid">
                {resources.map((r) => (
                  <div className="res-card" key={r.label}>
                    <div className="res-label">{r.label}</div>
                    <div className="res-value">{r.value}</div>
                    {r.pct !== null && (
                      <Meter
                        width={r.pct}
                        tone={r.pct < 70 ? 'ok' : r.pct < 88 ? 'warn' : 'err'}
                        large
                      />
                    )}
                  </div>
                ))}
              </div>
            )}
            {!info.length && resources.length <= 1 && (
              <Empty>Detail perangkat tidak dilaporkan router.</Empty>
            )}
          </>
        )}
      </div>
    </Panel>
  )
}
