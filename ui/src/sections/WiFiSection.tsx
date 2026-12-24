import type { Snapshot } from '../types'
import { fmtBytes, fmtSpeed, isNum } from '../format'
import { Chip, Empty, Panel, Subhead } from '../components/UI'

export function WiFiSection({ data }: { data: Snapshot }) {
  const wifi = data.wifi
  const ssids = wifi?.ssids ?? []
  const stations = wifi?.stations ?? []

  return (
    <Panel
      title="Wi-Fi"
      subtitle="SSID, counter trafik, dan klien nirkabel"
      badge={<span className="chip">{ssids.length} SSID</span>}
      testId="panel-wifi"
    >
      <div data-testid="wifi-body">
        {!wifi ? (
          <Empty>
            {data.errors?.wifi
              ? `Data Wi-Fi tidak tersedia: ${data.errors.wifi}`
              : 'Data Wi-Fi tidak tersedia di firmware ini.'}
          </Empty>
        ) : (
          <>
            {ssids.length ? (
              <div className="ssid-grid">
                {ssids.map((s) => (
                  <div className="ssid-card" key={s.index}>
                    <div className="ssid-name">{s.ssid || `SSID ${s.index}`}</div>
                    <div className="ssid-meta">
                      {s.band && <Chip tone="blue">{s.band}</Chip>}
                      <Chip>WLAN {s.index}</Chip>
                      {s.enabled === false && <Chip tone="red">Nonaktif</Chip>}
                      {s.hidden === true && <Chip tone="amber">Tersembunyi</Chip>}
                      {s.channel && <Chip>Ch {s.channel}</Chip>}
                      {s.standard && <Chip>{String(s.standard).toUpperCase()}</Chip>}
                    </div>
                    {s.bytes_sent !== undefined || s.bytes_received !== undefined ? (
                      <div className="ssid-stats">
                        {s.bytes_sent !== undefined && (
                          <div className="s">
                            <div className="k">Terkirim</div>
                            <div className="v">{fmtBytes(s.bytes_sent)}</div>
                          </div>
                        )}
                        {s.bytes_received !== undefined && (
                          <div className="s">
                            <div className="k">Diterima</div>
                            <div className="v">{fmtBytes(s.bytes_received)}</div>
                          </div>
                        )}
                      </div>
                    ) : (
                      <div className="cell-sub">Counter trafik tidak tersedia</div>
                    )}
                  </div>
                ))}
              </div>
            ) : (
              <Empty>Tidak ada SSID yang dilaporkan router.</Empty>
            )}

            {wifi.warnings?.map((w, i) => (
              <div className="cell-sub wifi-warning" key={i}>
                {w}
              </div>
            ))}

            <Subhead>Klien Wi-Fi Terhubung ({stations.length})</Subhead>
            {!stations.length ? (
              <Empty>Tidak ada klien Wi-Fi yang terdeteksi.</Empty>
            ) : (
              <div className="table-wrap">
                <table className="data-table compact">
                  <thead>
                    <tr>
                      <th>Perangkat</th>
                      <th>SSID</th>
                      <th>IP</th>
                      <th>Sinyal</th>
                      <th>Rate</th>
                    </tr>
                  </thead>
                  <tbody>
                    {stations.map((st, i) => {
                      const rssi = st.rssi_dbm
                      return (
                        <tr key={`${st.mac}-${i}`}>
                          <td>
                            <div className="cell-main">{st.hostname || st.mac}</div>
                            <div className="cell-sub mono">{st.mac}</div>
                          </td>
                          <td>
                            <div>{st.ssid || '—'}</div>
                            {st.band && <div className="cell-sub">{st.band}</div>}
                          </td>
                          <td className="mono cell-ip">{st.ip || '—'}</td>
                          <td>
                            <div className="badge-row">
                              {isNum(rssi) ? (
                                <Chip
                                  tone={
                                    Number(rssi) >= -55
                                      ? 'green'
                                      : Number(rssi) >= -70
                                        ? 'amber'
                                        : 'red'
                                  }
                                >
                                  {rssi} dBm
                                </Chip>
                              ) : (
                                <span className="muted">—</span>
                              )}
                            </div>
                          </td>
                          <td className="rate-cell">
                            <div className="small">↓ {fmtSpeed(st.rx_rate_mbps)}</div>
                            <div className="small muted">↑ {fmtSpeed(st.tx_rate_mbps)}</div>
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </>
        )}
      </div>
    </Panel>
  )
}
