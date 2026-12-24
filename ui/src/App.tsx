import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, fetchJson } from './api'
import type {
  Alert,
  ConfirmOptions,
  MacFilter,
  NotificationConfig,
  Session,
  Snapshot,
  ViewId,
  ActionResponse,
  DeleteEntryResponse,
} from './types'
import { LoginView } from './components/LoginView'
import { Sidebar, NAV_ITEMS } from './components/Sidebar'
import { Topbar } from './components/Topbar'
import { ConfirmModal, Toast, type ToastMessage } from './components/Overlays'
import { Warning } from './components/UI'
import {
  DevicesPage,
  MacFilterPage,
  OpticalPage,
  NotificationsPage,
  OverviewPage,
  SystemPage,
  WANPage,
  WiFiPage,
  type ViewActions,
} from './pages/Views'
import type { DeviceActionTarget } from './sections/DevicesSection'
import type { EntryDataset, MacFilterAction } from './sections/MacFilterSection'

const AUTO_REFRESH_MS = 15_000
const DEFAULT_COOLDOWN = 30

type Mode = 'login' | 'dashboard'

function loadAutoRefresh(): boolean {
  try {
    const v = localStorage.getItem('autoRefresh')
    return v === null ? true : v === '1'
  } catch {
    return true
  }
}

function saveAutoRefresh(v: boolean): void {
  try {
    localStorage.setItem('autoRefresh', v ? '1' : '0')
  } catch {
    /* ignore */
  }
}

function viewFromHash(): ViewId {
  const hash = window.location.hash.replace(/^#\/?/, '') as ViewId
  return NAV_ITEMS.some((i) => i.id === hash) ? hash : 'overview'
}

export default function App() {
  const [mode, setMode] = useState<Mode>('login')
  const [session, setSession] = useState<Session | null>(null)
  const [data, setData] = useState<Snapshot | null>(null)
  const [view, setView] = useState<ViewId>(viewFromHash)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [autoRefresh, setAutoRefresh] = useState(loadAutoRefresh)
  const [loading, setLoading] = useState(false)
  const [busy, setBusy] = useState(false)
  const [loginError, setLoginError] = useState('')
  const [cooldown, setCooldown] = useState(0)
  const [submitting, setSubmitting] = useState(false)
  const [confirmOptions, setConfirmOptions] = useState<ConfirmOptions | null>(null)
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [notifications, setNotifications] = useState<NotificationConfig | null>(null)
  const [notificationsLoading, setNotificationsLoading] = useState(false)

  const loadingRef = useRef(false)
  const busyRef = useRef(false)
  const modeRef = useRef<Mode>(mode)
  const autoRefreshRef = useRef(autoRefresh)
  const confirmOpenRef = useRef(false)
  const confirmResolveRef = useRef<((ok: boolean) => void) | null>(null)
  const toastIdRef = useRef(0)

  modeRef.current = mode
  autoRefreshRef.current = autoRefresh

  const showToast = useCallback((text: string, type: ToastMessage['type'] = 'info') => {
    toastIdRef.current += 1
    setToast({ id: toastIdRef.current, text, type })
  }, [])

  const startCooldown = useCallback((seconds?: number) => {
    const value = seconds && seconds > 0 ? Math.ceil(seconds) : 0
    setCooldown(value > 0 ? value : DEFAULT_COOLDOWN)
  }, [])

  useEffect(() => {
    if (cooldown <= 0) return
    const timer = window.setInterval(() => {
      setCooldown((prev) => (prev <= 1 ? 0 : prev - 1))
    }, 1000)
    return () => window.clearInterval(timer)
  }, [cooldown])

  const confirm = useCallback((options: ConfirmOptions): Promise<boolean> => {
    return new Promise((resolve) => {
      confirmResolveRef.current = resolve
      confirmOpenRef.current = true
      setConfirmOptions(options)
    })
  }, [])

  const resolveConfirm = useCallback((ok: boolean) => {
    confirmOpenRef.current = false
    setConfirmOptions(null)
    const resolve = confirmResolveRef.current
    confirmResolveRef.current = null
    if (resolve) resolve(ok)
  }, [])

  const syncSession = useCallback(async (): Promise<Session | null> => {
    try {
      const s = await fetchJson<Session>('/api/v1/session')
      setSession(s)
      return s
    } catch {
      return null
    }
  }, [])

  const handleUnauthorized = useCallback(
    (message?: string) => {
      setData(null)
      setMode('login')
      setSession((prev) => (prev ? { ...prev, authenticated: false } : prev))
      setLoginError(message || 'Sesi ke router berakhir. Silakan login kembali.')
      // Sinkronkan cooldown dari server agar tombol login langsung menunjukkan
      // hitung mundur bila login otomatis baru saja gagal.
      void syncSession().then((s) => {
        if (s && !s.authenticated && s.cooldown_seconds > 0) {
          startCooldown(s.cooldown_seconds)
        }
      })
    },
    [startCooldown, syncSession],
  )

  const call = useCallback(
    async <T,>(
      path: string,
      options: { method?: string; body?: unknown; skipAuthRedirect?: boolean } = {},
    ): Promise<T> => {
      try {
        return await fetchJson<T>(path, options)
      } catch (e) {
        if (e instanceof ApiError && e.status === 401 && !options.skipAuthRedirect) {
          handleUnauthorized(e.message)
        }
        throw e
      }
    },
    [handleUnauthorized],
  )

  const loadData = useCallback(
    async (authRedirect = true): Promise<ApiError | null> => {
      if (loadingRef.current) return null
      loadingRef.current = true
      setLoading(true)
      try {
        const snap = await call<Snapshot>('/api/v1/status', { skipAuthRedirect: !authRedirect })
        setData(snap)
        try {
          const a = await call<{ alerts?: Alert[] }>('/api/v1/alerts', {
            skipAuthRedirect: !authRedirect,
          })
          setAlerts(a.alerts ?? [])
        } catch {
          /* ignore */
        }
        return null
      } catch (e) {
        if (e instanceof ApiError) {
          if (e.status === 401) {
            // handleUnauthorized sudah dipanggil lewat call() bila authRedirect aktif.
          } else if (e.code === 'login_cooldown') {
            setMode('login')
            setLoginError(e.message)
            startCooldown(e.retryAfterSeconds)
            void syncSession()
          } else {
            showToast(`Gagal memuat data: ${e.message}`, 'error')
          }
          return e
        }
        showToast('Gagal memuat data: kesalahan tidak diketahui', 'error')
        return null
      } finally {
        loadingRef.current = false
        setLoading(false)
      }
    },
    [call, showToast, startCooldown, syncSession],
  )

  // Initial session bootstrap (including automatic login when env/.env
  // credentials are present).
  useEffect(() => {
    let cancelled = false
    const init = async () => {
      let s: Session
      try {
        s = await fetchJson<Session>('/api/v1/session')
      } catch (e) {
        if (!cancelled) {
          setMode('login')
          setLoginError(
            `Tidak dapat terhubung ke server API lokal: ${e instanceof Error ? e.message : 'kesalahan tidak diketahui'}`,
          )
        }
        return
      }
      if (cancelled) return
      setSession(s)
      if (s.authenticated) {
        setMode('dashboard')
        await loadData()
      } else if (s.has_credentials) {
        // Login otomatis terjadi saat data pertama diminta.
        setMode('dashboard')
        const err = await loadData(false)
        const s2 = await syncSession()
        if (cancelled) return
        setSession(s2)
        if (s2?.authenticated) {
          setMode('dashboard')
        } else {
          setMode('login')
          setLoginError(
            err
              ? `Login otomatis gagal: ${err.message}`
              : 'Login otomatis gagal. Silakan login manual.',
          )
          if (s2 && s2.cooldown_seconds > 0) startCooldown(s2.cooldown_seconds)
          else if (err?.retryAfterSeconds) startCooldown(err.retryAfterSeconds)
        }
      } else {
        setMode('login')
        if (s.cooldown_seconds > 0) startCooldown(s.cooldown_seconds)
      }
    }
    void init()
    return () => {
      cancelled = true
    }
    // Run once on mount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Auto-refresh + visibility refresh.
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (
        !autoRefreshRef.current ||
        document.hidden ||
        loadingRef.current ||
        busyRef.current ||
        confirmOpenRef.current ||
        modeRef.current !== 'dashboard'
      ) {
        return
      }
      void loadData()
    }, AUTO_REFRESH_MS)
    const onVisibility = () => {
      if (
        !document.hidden &&
        autoRefreshRef.current &&
        modeRef.current === 'dashboard' &&
        !loadingRef.current &&
        !busyRef.current &&
        !confirmOpenRef.current
      ) {
        void loadData()
      }
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [loadData])

  // Hash-based navigation (back/forward friendly).
  useEffect(() => {
    const onHash = () => setView(viewFromHash())
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  // Load notification config when its view is opened.
  useEffect(() => {
    if (view !== 'notifications') return
    let cancelled = false
    setNotificationsLoading(true)
    void call<NotificationConfig>('/api/v1/notifications')
      .then((c) => {
        if (!cancelled) setNotifications(c)
      })
      .catch(() => {
        /* ignore */
      })
      .finally(() => {
        if (!cancelled) setNotificationsLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [view, call])

  const navigate = useCallback((v: ViewId) => {
    setView(v)
    window.location.hash = v === 'overview' ? '' : `#${v}`
  }, [])

  const runDeviceAction = useCallback(
    async (action: 'block' | 'allow', target: DeviceActionTarget) => {
      if (busyRef.current) return
      const label = target.name || target.alias || target.mac || target.ip || 'perangkat'
      const identifier = target.mac || target.ip || ''
      const isBlock = action === 'block'
      const ok = await confirm({
        title: isBlock ? 'Blokir akses internet perangkat?' : 'Izinkan akses internet perangkat?',
        message: isBlock
          ? `"${label}" (${identifier}) akan kehilangan akses internet sampai diizinkan kembali.`
          : `"${label}" (${identifier}) akan diizinkan mengakses internet kembali.`,
        confirmLabel: isBlock ? 'Blokir' : 'Izinkan',
        tone: isBlock ? 'danger' : 'primary',
      })
      if (!ok) return
      busyRef.current = true
      setBusy(true)
      try {
        const body: Record<string, string> = {}
        for (const k of ['mac', 'ip', 'name', 'alias'] as const) {
          const val = target[k]
          if (val) body[k] = val
        }
        const res = await call<ActionResponse>(`/api/v1/devices/${action}`, {
          method: 'POST',
          body,
        })
        const msg = res.changed
          ? isBlock
            ? `Perangkat ${res.mac} diblokir.`
            : `Perangkat ${res.mac} diizinkan kembali.`
          : res.message || 'Tidak ada perubahan.'
        showToast(msg, res.changed ? 'success' : 'info')
        await loadData()
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) {
          showToast(e instanceof ApiError ? e.message : 'Aksi gagal.', 'error')
        }
      } finally {
        busyRef.current = false
        setBusy(false)
      }
    },
    [call, confirm, loadData, showToast],
  )

  const updateMacFilter = useCallback(
    async (payload: { enabled?: boolean; mode?: string; confirm?: boolean }) => {
      if (busyRef.current) return
      busyRef.current = true
      setBusy(true)
      try {
        await call<MacFilter>('/api/v1/macfilter', { method: 'PUT', body: payload })
        showToast('Pengaturan MAC filter diperbarui.', 'success')
        await loadData()
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) {
          showToast(
            e instanceof ApiError ? e.message : 'Gagal mengubah pengaturan MAC filter.',
            'error',
          )
        }
      } finally {
        busyRef.current = false
        setBusy(false)
      }
    },
    [call, loadData, showToast],
  )

  const deleteFilterEntry = useCallback(
    async (domain: string) => {
      if (busyRef.current || !domain) return
      busyRef.current = true
      setBusy(true)
      try {
        const res = await call<DeleteEntryResponse>('/api/v1/macfilter/entries/delete', {
          method: 'POST',
          body: { domain },
        })
        showToast(
          res.removed ? 'Entri MAC filter dihapus.' : 'Entri sudah tidak ada.',
          res.removed ? 'success' : 'info',
        )
        await loadData()
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) {
          showToast(e instanceof ApiError ? e.message : 'Gagal menghapus entri MAC filter.', 'error')
        }
      } finally {
        busyRef.current = false
        setBusy(false)
      }
    },
    [call, loadData, showToast],
  )

  const saveNotifications = useCallback(
    async (cfg: NotificationConfig) => {
      if (busyRef.current) return
      busyRef.current = true
      setBusy(true)
      try {
        const res = await call<NotificationConfig>('/api/v1/notifications', {
          method: 'PUT',
          body: cfg,
        })
        setNotifications(res)
        showToast('Konfigurasi notifikasi disimpan.', 'success')
      } catch (e) {
        if (!(e instanceof ApiError && e.status === 401)) {
          showToast(e instanceof ApiError ? e.message : 'Gagal menyimpan notifikasi.', 'error')
        }
      } finally {
        busyRef.current = false
        setBusy(false)
      }
    },
    [call, showToast],
  )

  const testNotification = useCallback(async () => {
    if (busyRef.current) return
    busyRef.current = true
    setBusy(true)
    try {
      await call('/api/v1/notifications/test', { method: 'POST', body: {} })
      showToast('Notifikasi uji dikirim.', 'success')
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) {
        showToast(e instanceof ApiError ? e.message : 'Gagal mengirim notifikasi uji.', 'error')
      }
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }, [call, showToast])

  const handleMacFilterAction = useCallback(
    async (action: MacFilterAction, ds?: EntryDataset) => {
      const mf = data?.macfilter
      if (!mf || busyRef.current) return
      const isWhite = mf.mode === 'whitelist'
      const count = mf.entries?.length ?? 0

      if (action === 'toggle') {
        if (mf.enabled) {
          const ok = await confirm({
            title: 'Nonaktifkan MAC filter?',
            message:
              'Semua perangkat akan kembali bisa mengakses internet. Daftar blokir/izin tetap tersimpan.',
            confirmLabel: 'Nonaktifkan',
            tone: 'primary',
          })
          if (ok) await updateMacFilter({ enabled: false })
        } else if (isWhite) {
          const ok = await confirm({
            title: 'Aktifkan mode whitelist?',
            message: `PERHATIAN: hanya ${count} perangkat di daftar izin yang akan bisa mengakses internet. Semua perangkat lain (termasuk perangkat yang sedang Anda pakai) akan terblokir.`,
            confirmLabel: 'Ya, aktifkan whitelist',
            tone: 'danger',
          })
          if (ok) await updateMacFilter({ enabled: true, mode: 'whitelist', confirm: true })
        } else {
          const ok = await confirm({
            title: 'Aktifkan MAC filter?',
            message: `Filter blacklist akan aktif. ${count} perangkat dalam daftar blokir akan kehilangan akses internet; perangkat lain tetap bebas.`,
            confirmLabel: 'Aktifkan',
            tone: 'primary',
          })
          if (ok) await updateMacFilter({ enabled: true })
        }
        return
      }

      if (action === 'mode-whitelist' && !isWhite) {
        const ok = await confirm({
          title: 'Ubah ke mode whitelist?',
          message: `Mode whitelist membalik arti daftar: hanya perangkat dalam daftar yang boleh mengakses internet. ${
            mf.enabled
              ? `Filter sedang aktif, jadi ${count} perangkat lain di luar daftar akan langsung terblokir.`
              : 'Filter sedang nonaktif; aturan baru berlaku saat filter diaktifkan.'
          }`,
          confirmLabel: 'Ubah ke whitelist',
          tone: 'danger',
        })
        if (ok) {
          await updateMacFilter(mf.enabled ? { mode: 'whitelist', confirm: true } : { mode: 'whitelist' })
        }
        return
      }

      if (action === 'mode-blacklist' && isWhite) {
        const ok = await confirm({
          title: 'Ubah ke mode blacklist?',
          message: `Mode blacklist membalik arti daftar: ${count} perangkat dalam daftar akan diblokir dari internet${
            mf.enabled ? ' (filter sedang aktif)' : ' saat filter diaktifkan'
          }.`,
          confirmLabel: 'Ubah ke blacklist',
          tone: 'danger',
        })
        if (ok) await updateMacFilter({ mode: 'blacklist' })
        return
      }

      if (action === 'delete-entry' && ds?.domain) {
        const mac = ds.mac || ''
        const alias = ds.alias || ''
        const ok = await confirm({
          title: isWhite ? 'Blokir perangkat ini?' : 'Izinkan perangkat ini?',
          message: isWhite
            ? `Hapus "${alias || mac}" (${mac}) dari daftar izin? Perangkat ini akan kehilangan akses internet bila whitelist aktif.`
            : `Hapus "${alias || mac}" (${mac}) dari daftar blokir? Perangkat ini akan bisa mengakses internet kembali.`,
          confirmLabel: isWhite ? 'Blokir' : 'Izinkan',
          tone: isWhite ? 'danger' : 'primary',
        })
        if (ok) await deleteFilterEntry(ds.domain)
      }
    },
    [confirm, data, deleteFilterEntry, updateMacFilter],
  )

  const handleManualAction = useCallback(
    (action: 'block' | 'allow' | 'invalid', mac: string, alias: string) => {
      if (action === 'invalid') {
        showToast('Format MAC tidak valid. Contoh: AA:BB:CC:DD:EE:FF', 'error')
        return
      }
      void runDeviceAction(action, { mac, alias: alias || undefined })
    },
    [runDeviceAction, showToast],
  )

  const handleLogin = useCallback(
    async (username: string, password: string) => {
      if (cooldown > 0 || submitting) return
      setSubmitting(true)
      setLoginError('')
      try {
        const s = await call<Session>('/api/v1/login', {
          method: 'POST',
          body: { username, password },
          skipAuthRedirect: true,
        })
        setSession(s)
        setMode('dashboard')
        showToast('Berhasil login ke router.', 'success')
        await loadData()
      } catch (e) {
        if (e instanceof ApiError) {
          if (e.code === 'login_cooldown') startCooldown(e.retryAfterSeconds)
          else if (e.status === 401) startCooldown(DEFAULT_COOLDOWN)
          setLoginError(e.message || 'Login gagal.')
        } else {
          setLoginError('Login gagal.')
        }
      } finally {
        setSubmitting(false)
      }
    },
    [call, cooldown, loadData, showToast, startCooldown, submitting],
  )

  const handleLogout = useCallback(async () => {
    const ok = await confirm({
      title: 'Keluar dari sesi?',
      message: 'Sesi lokal di server akan dihapus. Anda perlu login lagi untuk melihat data router.',
      confirmLabel: 'Keluar',
      tone: 'danger',
    })
    if (!ok) return
    try {
      const s = await call<Session>('/api/v1/logout', {
        method: 'POST',
        body: {},
        skipAuthRedirect: true,
      })
      setSession(s)
      setData(null)
      setMode('login')
      showToast('Sesi lokal dihapus.', 'info')
    } catch (e) {
      showToast(e instanceof ApiError ? e.message : 'Gagal keluar.', 'error')
    }
  }, [call, confirm, showToast])

  const actions: ViewActions = {
    busy,
    onDeviceAction: (action, target) => void runDeviceAction(action, target),
    onMacFilterAction: (action, ds) => void handleMacFilterAction(action, ds),
    onManualAction: handleManualAction,
    onNavigate: navigate,
  }

  if (mode === 'login' || !session?.authenticated) {
    return (
      <>
        <LoginView
          session={session}
          error={loginError}
          cooldown={cooldown}
          submitting={submitting}
          onLogin={(u, p) => void handleLogin(u, p)}
        />
        <ConfirmModal options={confirmOptions} onResolve={resolveConfirm} />
        <Toast toast={toast} onClose={() => setToast(null)} />
      </>
    )
  }

  const partialErrors = data?.errors ? Object.entries(data.errors) : []
  const renderView = () => {
    if (!data) {
      return (
        <div className="loading-view" data-testid="loading-view">
          <div className="spinner" />
          <p className="muted">Memuat data dari router…</p>
        </div>
      )
    }
    switch (view) {
      case 'devices':
        return <DevicesPage data={data} actions={actions} />
      case 'macfilter':
        return <MacFilterPage data={data} actions={actions} />
      case 'wan':
        return <WANPage data={data} />
      case 'optical':
        return <OpticalPage data={data} />
      case 'wifi':
        return <WiFiPage data={data} />
      case 'system':
        return <SystemPage data={data} />
      case 'notifications':
        return (
          <NotificationsPage
            config={notifications}
            loading={notificationsLoading}
            busy={busy}
            onSave={(cfg) => void saveNotifications(cfg)}
            onTest={() => void testNotification()}
          />
        )
      default:
        return <OverviewPage data={data} actions={actions} alerts={alerts} />
    }
  }

  return (
    <div className="app-shell">
      <Sidebar
        view={view}
        onSelect={navigate}
        session={session}
        data={data}
        open={sidebarOpen}
        onClose={() => setSidebarOpen(false)}
      />
      <div className="main-area">
        <Topbar
          view={view}
          session={session}
          autoRefresh={autoRefresh}
          loading={loading}
          onToggleAutoRefresh={(v) => {
            setAutoRefresh(v)
            saveAutoRefresh(v)
          }}
          onRefresh={() => void loadData()}
          onLogout={() => void handleLogout()}
          onOpenMenu={() => setSidebarOpen(true)}
        />
        <main className="content">
          {partialErrors.length > 0 && (
            <Warning className="partial-errors" testId="partial-errors">
              <span data-testid="partial-errors-text">
                Sebagian data tidak dapat dibaca:{' '}
                {partialErrors.map(([k, v]) => `${k} — ${v}`).join('; ')}
              </span>
            </Warning>
          )}
          <div key={view} className="view-enter">
            {renderView()}
          </div>
          <footer className="footer muted small">
            Data diambil langsung dari halaman admin router. Hanya aksi MAC filter yang mengubah
            pengaturan router.
          </footer>
        </main>
      </div>
      <ConfirmModal options={confirmOptions} onResolve={resolveConfirm} />
      <Toast toast={toast} onClose={() => setToast(null)} />
    </div>
  )
}
