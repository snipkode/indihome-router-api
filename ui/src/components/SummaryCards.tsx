import { Activity, Globe, Radio, Users } from 'lucide-react'
import type { Snapshot } from '../types'
import {
  fmtDbm,
  fmtNum,
  isNum,
  opticalQuality,
  wanIsConnected,
  wanStatusLabel,
} from '../format'
import { Chip } from './UI'

export function SummaryCards({ data }: { data: Snapshot }) {
  const errors = data.errors ?? {}
  const wans = data.wan ?? []
  const wan =
    wans.find((w) => String(w.service || '').toUpperCase() === 'INTERNET') ||
    wans.find((w) => w.type === 'PPPoE') ||
    wans[0]
  const connected = wan ? wanIsConnected(wan) : false
  const wanSubParts = wan
    ? [wan.ip_address, wan.username, isNum(wan.vlan) ? `VLAN ${wan.vlan}` : null].filter(Boolean)
    : []

  const rec = data.optical?.records?.[0]
  const rx = rec?.rx_dbm
  const q = opticalQuality(rx)
  const ont = data.ont
  const clients = data.clients ?? []
  const onlineCount = clients.filter((c) => c.online).length
  const blockedCount = clients.filter((c) => c.blocked).length
  const mf = data.macfilter

  return (
    <div className="summary-grid" data-testid="summary">
      <div className={`summary-card tone-${!wan ? 'warn' : connected ? 'ok' : 'err'}`}>
        <div className="summary-top">
          <div className="summary-label">Status Internet</div>
          <div className="summary-icon">
            <Globe size={19} />
          </div>
        </div>
        <div className="summary-value">{wan ? wanStatusLabel(wan) : '—'}</div>
        <div className="summary-sub">
          {wan
            ? wanSubParts.join(' · ') || wan.name || ''
            : errors.wan || 'Data WAN tidak tersedia'}
        </div>
        <div className="summary-foot">
          {wan?.type && <Chip tone="blue">{wan.type}</Chip>}
          {wan?.service && <Chip tone="green">{wan.service}</Chip>}
        </div>
      </div>

      <div className={`summary-card tone-${rec ? q.tone : 'warn'}`}>
        <div className="summary-top">
          <div className="summary-label">Sinyal Optik</div>
          <div className="summary-icon">
            <Activity size={19} />
          </div>
        </div>
        <div className="summary-value">
          {isNum(rx) ? Number(rx).toFixed(2) : '—'}
          {isNum(rx) && <small>dBm</small>}
        </div>
        <div className="summary-sub">
          {rec
            ? `TX ${fmtDbm(rec.tx_dbm)} · Suhu ${fmtNum(rec.temperature_c, 1)}°C`
            : errors.optical || 'Data optik tidak tersedia'}
        </div>
        {rec && (
          <div className="summary-foot">
            <Chip tone={q.tone === 'ok' ? 'green' : q.tone === 'warn' ? 'amber' : 'red'}>
              {q.label}
            </Chip>
          </div>
        )}
      </div>

      <div className={`summary-card tone-${!ont ? 'warn' : ont.online ? 'ok' : 'err'}`}>
        <div className="summary-top">
          <div className="summary-label">Status ONT</div>
          <div className="summary-icon">
            <Radio size={19} />
          </div>
        </div>
        <div className="summary-value">
          {ont?.status || '—'}
          {ont?.pon_mode && <small>{ont.pon_mode.toUpperCase()}</small>}
        </div>
        <div className="summary-sub">
          {ont?.status
            ? ont.online
              ? 'ONU terdaftar di OLT (online)'
              : 'ONU belum terdaftar di OLT (offline)'
            : errors.ont || 'Status ONT tidak tersedia'}
        </div>
        {ont && (
          <div className="summary-foot">
            <Chip tone={ont.online ? 'green' : 'red'}>{ont.online ? 'Online' : 'Offline'}</Chip>
          </div>
        )}
      </div>

      <div className="summary-card tone-purple">
        <div className="summary-top">
          <div className="summary-label">Perangkat Terhubung</div>
          <div className="summary-icon">
            <Users size={19} />
          </div>
        </div>
        <div className="summary-value">
          {onlineCount}
          <small>dari {clients.length} perangkat</small>
        </div>
        <div className="summary-sub">
          {clients.length
            ? `${blockedCount} diblokir · ${clients.length - onlineCount} offline`
            : errors.clients || 'Belum ada perangkat terdeteksi'}
        </div>
        {mf && (
          <div className="summary-foot">
            <Chip
              tone={mf.enabled ? (mf.mode === 'whitelist' ? 'purple' : 'amber') : undefined}
            >
              {mf.enabled
                ? `Filter ${mf.mode === 'whitelist' ? 'whitelist' : 'blacklist'}: aktif`
                : 'MAC filter nonaktif'}
            </Chip>
          </div>
        )}
      </div>
    </div>
  )
}
