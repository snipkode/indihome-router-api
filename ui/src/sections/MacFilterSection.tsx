import { useState, type FormEvent } from 'react'
import { Ban, Check } from 'lucide-react'
import type { Snapshot } from '../types'
import { MAC_RE } from '../format'
import { Chip, Empty, Panel, Subhead, Warning } from '../components/UI'

export type MacFilterAction =
  | 'toggle'
  | 'mode-whitelist'
  | 'mode-blacklist'
  | 'delete-entry'

export interface EntryDataset {
  domain?: string
  mac?: string
  alias?: string
}

export function MacFilterSection({
  data,
  busy,
  onAction,
  onManual,
}: {
  data: Snapshot
  busy: boolean
  onAction: (action: MacFilterAction, ds?: EntryDataset) => void
  onManual: (action: 'block' | 'allow' | 'invalid', mac: string, alias: string) => void
}) {
  const [mac, setMac] = useState('')
  const [alias, setAlias] = useState('')
  const mf = data.macfilter
  const isWhite = mf?.mode === 'whitelist'
  const entries = mf?.entries ?? []

  const submitManual = (e: FormEvent) => {
    e.preventDefault()
    const normalized = mac.trim().toUpperCase()
    if (!MAC_RE.test(normalized)) {
      onManual('invalid', normalized, alias.trim())
      return
    }
    onManual(isWhite ? 'allow' : 'block', normalized, alias.trim())
    setMac('')
    setAlias('')
  }

  return (
    <Panel
      title="MAC Filter"
      subtitle="Daftar blokir/izin dan pengaturan filter"
      badge={
        <span className="badge-row" data-testid="macfilter-badge">
          {mf ? (
            <>
              <Chip tone={mf.enabled ? 'green' : undefined}>{mf.enabled ? 'Aktif' : 'Nonaktif'}</Chip>
              <Chip tone={isWhite ? 'purple' : 'amber'}>{isWhite ? 'Whitelist' : 'Blacklist'}</Chip>
            </>
          ) : (
            <Chip>Tidak tersedia</Chip>
          )}
        </span>
      }
      testId="panel-macfilter"
    >
      <div data-testid="macfilter-body">
        {!mf ? (
          <Empty>
            {data.errors?.macfilter
              ? `Data MAC filter tidak tersedia: ${data.errors.macfilter}`
              : 'Data MAC filter tidak tersedia di firmware ini.'}
          </Empty>
        ) : (
          <>
            <div className="mf-controls" data-testid="mf-controls">
              <button
                type="button"
                className={`btn btn-sm ${mf.enabled ? 'btn-ghost' : 'btn-primary'}`}
                disabled={busy}
                data-mf-action="toggle"
                data-testid="mf-toggle"
                onClick={() => onAction('toggle')}
              >
                {mf.enabled ? 'Nonaktifkan filter' : 'Aktifkan filter'}
              </button>
              <div className="segmented" role="group" aria-label="Mode MAC filter">
                <button
                  type="button"
                  className={!isWhite ? 'active' : ''}
                  disabled={busy}
                  data-mf-action="mode-blacklist"
                  data-testid="mf-mode-blacklist"
                  onClick={() => !isWhite || onAction('mode-blacklist')}
                >
                  Blacklist
                </button>
                <button
                  type="button"
                  className={isWhite ? 'active' : ''}
                  disabled={busy}
                  data-mf-action="mode-whitelist"
                  data-testid="mf-mode-whitelist"
                  onClick={() => isWhite || onAction('mode-whitelist')}
                >
                  Whitelist
                </button>
              </div>
            </div>

            <p className="mf-desc">
              {isWhite
                ? 'Mode whitelist: hanya perangkat yang ada di daftar izin yang bisa mengakses internet. Semua perangkat lain diblokir.'
                : 'Mode blacklist: perangkat yang ada di daftar blokir tidak bisa mengakses internet. Perangkat lain bebas.'}
            </p>

            {!mf.enabled && (
              <Warning className="mf-notice">
                MAC filter sedang nonaktif, jadi daftar di bawah belum berpengaruh. Aktifkan filter
                agar blokir/izin berlaku.
              </Warning>
            )}
            {isWhite && mf.enabled && (
              <Warning className="mf-notice">
                Mode whitelist aktif: hanya {entries.length} perangkat terdaftar yang bisa mengakses
                internet.
              </Warning>
            )}

            <Subhead>{isWhite ? `Daftar izin (${entries.length})` : `Daftar blokir (${entries.length})`}</Subhead>
            <div className="entry-list">
              {!entries.length ? (
                <Empty>
                  {isWhite ? 'Belum ada perangkat di daftar izin.' : 'Belum ada perangkat yang diblokir.'}
                </Empty>
              ) : (
                entries.map((e) => (
                  <div className="entry-row" key={e.domain || e.mac} data-testid="entry-row">
                    <div className="entry-info">
                      <div className="entry-name">{e.alias || e.mac || 'Tanpa nama'}</div>
                      <div className="entry-mac mono">{e.mac || ''}</div>
                    </div>
                    <button
                      type="button"
                      className={`btn btn-sm ${isWhite ? 'btn-danger' : 'btn-success'}`}
                      disabled={busy}
                      data-mf-action="delete-entry"
                      data-domain={e.domain || ''}
                      data-mac={e.mac || ''}
                      data-alias={e.alias || ''}
                      onClick={() => onAction('delete-entry', { domain: e.domain, mac: e.mac, alias: e.alias })}
                    >
                      {isWhite ? <Ban size={14} aria-hidden="true" /> : <Check size={14} aria-hidden="true" />}
                      {isWhite ? 'Blokir' : 'Izinkan'}
                    </button>
                  </div>
                ))
              )}
            </div>

            <form className="manual-form" onSubmit={submitManual} data-testid="manual-filter-form">
              <div className="manual-title">{isWhite ? 'Izinkan MAC manual' : 'Blokir MAC manual'}</div>
              <input
                className="input input-mono"
                name="mac"
                value={mac}
                onChange={(e) => setMac(e.target.value)}
                placeholder="AA:BB:CC:DD:EE:FF"
                maxLength={17}
                required
                aria-label="Alamat MAC"
                spellCheck={false}
                autoCapitalize="characters"
              />
              <input
                className="input"
                name="alias"
                value={alias}
                onChange={(e) => setAlias(e.target.value)}
                placeholder="Nama perangkat (opsional)"
                maxLength={64}
                aria-label="Nama perangkat"
              />
              <button
                type="submit"
                className={`btn btn-sm ${isWhite ? 'btn-success' : 'btn-danger'}`}
                disabled={busy}
              >
                {isWhite ? 'Izinkan' : 'Blokir'}
              </button>
            </form>
          </>
        )}
      </div>
    </Panel>
  )
}
