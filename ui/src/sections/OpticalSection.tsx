import type { Snapshot } from '../types'
import { fmtBytes, fmtCount, fmtDbm, fmtNum, isNum, opticalQuality } from '../format'
import { Empty, Meter, Panel, StatTile, Subhead } from '../components/UI'

export function OpticalSection({ data }: { data: Snapshot }) {
  const opt = data.optical
  const rec = opt?.records?.[0]
  const q = opticalQuality(rec?.rx_dbm)

  return (
    <Panel
      title="Sinyal Optik"
      subtitle="Redaman fiber, modul optik, dan statistik PON"
      badge={
        rec ? (
          <span className={`pill ${q.pill}`} data-testid="optical-badge">
            {q.label}
          </span>
        ) : (
          <span className="pill pill-muted" data-testid="optical-badge">
            Tidak tersedia
          </span>
        )
      }
      testId="panel-optical"
    >
      <div data-testid="optical-body">
        {!rec ? (
          <Empty>
            {data.errors?.optical
              ? `Data optik tidak tersedia: ${data.errors.optical}`
              : 'Data optik tidak tersedia di firmware ini.'}
          </Empty>
        ) : (
          <>
            <div className="optical-hero">
              <div className="optical-hero-main">
                <div className="summary-label">RX Power</div>
                <div className={`optical-rx tone-text-${q.tone}`}>
                  {isNum(rec.rx_dbm) ? Number(rec.rx_dbm).toFixed(2) : '—'}
                  <small>dBm</small>
                </div>
                <Meter
                  width={
                    isNum(rec.rx_dbm)
                      ? Math.max(4, Math.min(100, ((Number(rec.rx_dbm) + 32) / 17) * 100))
                      : 0
                  }
                  tone={q.tone}
                />
                <div className="meter-scale">
                  <span>-32 dBm</span>
                  <span>-15 dBm</span>
                </div>
              </div>
              <div className="optical-hero-side">
                <div className="small">
                  <span className="muted">TX Power </span>
                  <strong>{fmtDbm(rec.tx_dbm)}</strong>
                </div>
                <div className="small">
                  <span className="muted">Link </span>
                  <strong>{rec.link || '—'}</strong>
                </div>
                {rec.los !== undefined && rec.los !== '' && (
                  <div className="small">
                    <span className="muted">LOS </span>
                    <strong>{String(rec.los) === '0' ? 'Normal' : String(rec.los)}</strong>
                  </div>
                )}
              </div>
            </div>

            <div className="stat-grid">
              {isNum(rec.temperature_c) && (
                <StatTile label="Suhu" value={`${fmtNum(rec.temperature_c, 1)} °C`} />
              )}
              {isNum(rec.voltage_mv) && (
                <StatTile label="Tegangan" value={`${(Number(rec.voltage_mv) / 1000).toFixed(2)} V`} />
              )}
              {isNum(rec.bias_ma) && (
                <StatTile label="Bias" value={`${fmtNum(rec.bias_ma, 1)} mA`} />
              )}
              {isNum(rec.distance_km) && (
                <StatTile label="Jarak" value={`${fmtNum(rec.distance_km, 2)} km`} />
              )}
              {isNum(rec.rx_nm) && <StatTile label="RX λ" value={`${fmtNum(rec.rx_nm, 0)} nm`} />}
              {isNum(rec.tx_nm) && <StatTile label="TX λ" value={`${fmtNum(rec.tx_nm, 0)} nm`} />}
              {rec.vendor && <StatTile label="Vendor" value={rec.vendor} />}
              {rec.serial && <StatTile label="Serial Modul" value={rec.serial} />}
              {rec.date && <StatTile label="Tanggal" value={rec.date} />}
            </div>

            {opt?.stats?.[0] && (
              <div className="optical-stats">
                <Subhead>Statistik PON</Subhead>
                <div className="stat-grid">
                  {opt.stats[0].bytes_sent !== undefined && (
                    <StatTile label="Bytes Terkirim" value={fmtBytes(opt.stats[0].bytes_sent)} />
                  )}
                  {opt.stats[0].bytes_received !== undefined && (
                    <StatTile
                      label="Bytes Diterima"
                      value={fmtBytes(opt.stats[0].bytes_received)}
                    />
                  )}
                  {opt.stats[0].packets_sent !== undefined && (
                    <StatTile
                      label="Paket Terkirim"
                      value={fmtCount(opt.stats[0].packets_sent)}
                    />
                  )}
                  {opt.stats[0].packets_received !== undefined && (
                    <StatTile
                      label="Paket Diterima"
                      value={fmtCount(opt.stats[0].packets_received)}
                    />
                  )}
                  {opt.stats[0].errors_sent !== undefined && (
                    <StatTile label="Error Kirim" value={fmtCount(opt.stats[0].errors_sent)} />
                  )}
                  {opt.stats[0].errors_received !== undefined && (
                    <StatTile label="Error Terima" value={fmtCount(opt.stats[0].errors_received)} />
                  )}
                  {opt.stats[0].discards_received !== undefined && (
                    <StatTile label="Discard" value={fmtCount(opt.stats[0].discards_received)} />
                  )}
                </div>
              </div>
            )}
          </>
        )}
      </div>
    </Panel>
  )
}
