export type NumLike = number | string | null | undefined

export function isNum(v: NumLike): boolean {
  return v !== null && v !== undefined && v !== '' && Number.isFinite(Number(v))
}

export function fmtNum(v: NumLike, digits = 1): string {
  if (!isNum(v)) return '—'
  return Number(v).toFixed(digits)
}

export function fmtDbm(v: NumLike): string {
  if (!isNum(v)) return '—'
  return `${Number(v).toFixed(2)} dBm`
}

export function fmtBytes(n: NumLike): string {
  if (!isNum(n)) return '—'
  let value = Number(n)
  if (value < 1024) return `${value} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let i = -1
  do {
    value /= 1024
    i++
  } while (value >= 1024 && i < units.length - 1)
  return `${value.toFixed(value >= 100 ? 0 : value >= 10 ? 1 : 2)} ${units[i]}`
}

export function fmtDuration(sec: NumLike): string {
  if (!isNum(sec) || Number(sec) <= 0) return '—'
  const total = Math.floor(Number(sec))
  const d = Math.floor(total / 86400)
  const h = Math.floor((total % 86400) / 3600)
  const m = Math.floor((total % 3600) / 60)
  if (d > 0) return `${d} hari ${h} jam`
  if (h > 0) return `${h} jam ${m} mnt`
  return `${m} mnt`
}

export function fmtTime(iso?: string | null): string {
  const d = iso ? new Date(iso) : new Date()
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleTimeString('id-ID', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

export function fmtSpeed(v: NumLike): string {
  if (!isNum(v)) return '—'
  const n = Number(v)
  return `${n >= 100 || Number.isInteger(n) ? n.toFixed(0) : n.toFixed(1)} Mbps`
}

export function fmtCount(v: NumLike): string {
  if (!isNum(v)) return '—'
  return Number(v).toLocaleString('id-ID')
}

export function extractPercent(s?: string | null): number | null {
  if (s === null || s === undefined) return null
  const m = String(s).match(/-?\d+(\.\d+)?/)
  if (!m) return null
  const n = Number(m[0])
  return Number.isFinite(n) ? Math.max(0, Math.min(100, n)) : null
}

export function wanIsConnected(w: { status?: string; connection_status?: string }): boolean {
  return /^(connected|up|online)$/i.test(String(w.status || w.connection_status || '').trim())
}

export function wanStatusLabel(w: { status?: string; connection_status?: string }): string {
  const s = String(w.status || w.connection_status || '').trim()
  switch (s.toLowerCase()) {
    case 'connected':
      return 'Terhubung'
    case 'disconnected':
      return 'Terputus'
    case 'connecting':
      return 'Menghubungkan'
    case 'disconnecting':
      return 'Memutus'
    default:
      return s || 'Tidak diketahui'
  }
}

export function opticalQuality(rx: NumLike): {
  label: string
  tone: 'ok' | 'warn' | 'err'
  pill: string
} {
  if (!isNum(rx)) return { label: 'Tidak tersedia', tone: 'warn', pill: 'pill-muted' }
  const v = Number(rx)
  if (v >= -25) return { label: 'Sinyal baik', tone: 'ok', pill: 'pill-ok' }
  if (v >= -28) return { label: 'Sinyal cukup', tone: 'warn', pill: 'pill-warn' }
  return { label: 'Sinyal lemah', tone: 'err', pill: 'pill-err' }
}

export const MAC_RE = /^([0-9A-F]{2}:){5}[0-9A-F]{2}$/
