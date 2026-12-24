import { useState, type FormEvent } from 'react'
import { AlertTriangle, LockKeyhole, Router, ShieldCheck, Wifi } from 'lucide-react'
import type { Session } from '../types'

export function LoginView({
  session,
  error,
  cooldown,
  submitting,
  onLogin,
}: {
  session: Session | null
  error: string
  cooldown: number
  submitting: boolean
  onLogin: (username: string, password: string) => void
}) {
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (cooldown > 0 || submitting) return
    onLogin(username.trim(), password)
  }

  const btnLabel =
    cooldown > 0
      ? `Coba lagi dalam ${cooldown} detik…`
      : submitting
        ? 'Menghubungi router…'
        : 'Masuk'

  return (
    <div className="login-layout" data-testid="login-view">
      <div className="login-hero">
        <div className="login-hero-top">
          <div className="brand-logo lg" aria-hidden="true">
            <Router size={28} />
          </div>
          <span className="chip chip-blue">Huawei ONT · IndiHome</span>
        </div>
        <div>
          <h2>Pantau & kelola akses internet router Anda</h2>
          <p>
            Dashboard lokal untuk status koneksi, sinyal optik, perangkat terhubung, dan
            blokir/izinkan perangkat lewat MAC filter.
          </p>
          <ul className="hero-features">
            <li>
              <Wifi size={16} /> Status WAN, optik, ONT, dan Wi-Fi langsung dari router
            </li>
            <li>
              <ShieldCheck size={16} /> Blokir / izinkan internet per perangkat dengan konfirmasi
            </li>
            <li>
              <LockKeyhole size={16} /> Berjalan di localhost, kredensial hanya di memori server
            </li>
          </ul>
        </div>
        <div className="hero-target mono">{session?.router_url || 'http://192.168.100.1'}</div>
      </div>

      <div className="login-panel">
        <div className="login-card">
          <div className="login-icon" aria-hidden="true">
            <LockKeyhole size={24} />
          </div>
          <h2>Masuk ke Router</h2>
          <p className="muted">
            Masukkan username dan password admin router IndiHome Anda. Kredensial hanya dipakai
            untuk login ke router dan disimpan di memori server lokal selama proses ini berjalan.
          </p>

          <form onSubmit={submit} autoComplete="off" data-testid="login-form">
            <label className="field">
              <span>Username admin</span>
              <input
                className="input"
                name="username"
                type="text"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="username"
                autoCapitalize="none"
                spellCheck={false}
                required
                data-testid="login-username"
              />
            </label>
            <label className="field">
              <span>Password admin</span>
              <input
                className="input"
                name="password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="current-password"
                required
                data-testid="login-password"
              />
            </label>

            {error && (
              <div className="alert alert-error" data-testid="login-error">
                {error}
              </div>
            )}

            <div className="alert alert-warn">
              <AlertTriangle size={17} aria-hidden="true" />
              <span>
                <strong>Perhatian:</strong> 3× login gagal dapat mengunci halaman admin router
                sementara. Aplikasi tidak mencoba ulang otomatis; setelah gagal, tunggu minimal 30
                detik sebelum mencoba lagi.
              </span>
            </div>

            <button
              className="btn btn-primary btn-block"
              type="submit"
              disabled={cooldown > 0 || submitting}
              data-testid="login-submit"
            >
              {btnLabel}
            </button>
          </form>

          <p className="login-hint muted">
            Bisa juga lewat file: salin <code>.env.example</code> menjadi <code>.env</code>, isi{' '}
            <code>ROUTER_USERNAME</code> dan <code>ROUTER_PASSWORD</code>, lalu jalankan ulang
            server agar login otomatis.
          </p>
        </div>
      </div>
    </div>
  )
}
