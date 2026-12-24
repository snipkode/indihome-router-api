# IndiHome Router API + Dashboard

REST API lokal (Go, stdlib saja) dan dashboard web untuk Huawei ONT IndiHome
(`http://192.168.100.1`, mis. HG8245X6-8N-30 / HG8145V5, `CfgMode=INATELKOM2`).

Fitur:

- Status perangkat, optik (RX/TX dBm, suhu, tegangan, bias), WAN/PPPoE, ONT/PON,
  Wi-Fi (SSID, counter, klien), daftar perangkat terhubung.
- **Blokir / izinkan akses internet per perangkat** lewat MAC Filter router
  (blacklist/whitelist), plus kelola entri MAC manual.
- Dashboard web gelap berbahasa Indonesia dengan navigasi sidebar (React + Vite),
  login card, auto-refresh 15 detik, konfirmasi untuk aksi berisiko, dan mode demo
  tanpa router.
- Hanya MAC filter yang mengubah konfigurasi router; tidak ada reboot / ubah WAN / dll.

> **Peringatan keamanan & lockout**
>
> - Halaman admin router mengunci login sementara setelah **3x password salah**.
>   Aplikasi ini **tidak pernah** mencoba ulang otomatis setelah login gagal.
>   Setelah gagal, tunggu minimal 30 detik (cooldown lokal) sebelum mencoba lagi.
>   Jika router sudah mengunci, tunggu beberapa menit atau reboot router lewat tombol fisik.
> - API ini tidak punya autentikasi sendiri karena ditujukan untuk localhost.
>   Default listen `127.0.0.1:8787`. Jangan bind ke `0.0.0.0` di jaringan tidak tepercaya.
> - Kredensial dari form login hanya disimpan di memori proses (hilang saat server berhenti).
>   Jangan menulis password ke `.env` di komputer bersama.

## Menjalankan

Butuh Go 1.22+ (diuji dengan Go 1.27). Frontend React/Vite sudah di-build ke
`internal/web/dist` dan di-embed ke binary Go, jadi menjalankan server tidak
membutuhkan Node. Untuk mengubah UI, lihat bagian "Frontend" di bawah.

```bash
cd indihome-router-api

# 1) Coba dulu tanpa router (data demo):
go run ./cmd/router-api -demo
# buka http://127.0.0.1:8787

# 2) Pakai router asli:
go run ./cmd/router-api
# buka http://127.0.0.1:8787 lalu login dengan username/password admin router
```

Atau isi `.env` (salin dari `.env.example`) dengan `ROUTER_USERNAME` dan
`ROUTER_PASSWORD` (atau `ROUTER_PASSWORD_B64`); kredensial dari environment asli
menang atas `.env`. Login otomatis terjadi saat data pertama diminta.

Build binary:

```bash
go build -o router-api ./cmd/router-api
./router-api            # serve
./router-api probe      # cek endpoint yang tersedia di firmware Anda
```

Opsi `serve`: `-listen 127.0.0.1:8787`, `-demo`.

## Cara kerja blokir / izin

Router memakai **MAC Filter** global (`/html/bbsp/macfilter/macfilter.asp`):

- `enableFilter` — filter aktif/nonaktif.
- `Mode` — `0` = **blacklist** (MAC di daftar diblokir, lainnya bebas),
  `1` = **whitelist** (hanya MAC di daftar yang boleh, lainnya diblokir).

Perilaku API:

| Kondisi | Blokir perangkat | Izinkan perangkat |
|---|---|---|
| Blacklist, filter aktif | Tambah MAC ke daftar | Hapus MAC dari daftar |
| Blacklist, filter nonaktif | **Aktifkan filter blacklist** lalu tambah MAC | Hapus MAC dari daftar (jika ada) |
| Whitelist, filter aktif | Hapus MAC dari daftar izin | Tambah MAC ke daftar izin |
| Whitelist, filter nonaktif | `409 mode_conflict` — tidak mengubah apa pun | `409 mode_conflict` — tidak mengubah apa pun |

- Mengubah ke / mengaktifkan **whitelist** saat mengaktifkan filter wajib
  `confirm: true`; tanpa itu API membalas `409 confirmation_required`.
  Dashboard selalu menampilkan dialog konfirmasi.
- Saat mengaktifkan filter di tengah aksi blokir (blacklist), API membaca ulang
  halaman MAC filter agar token untuk operasi berikutnya masih segar.
- Setiap perubahan diverifikasi dengan membaca ulang halaman MAC filter; jika
  router tidak menerapkan perubahan, API membalas `502 not_applied`.
- MAC yang dikenali router hanya berlaku saat perangkat terhubung ke jaringan
  router (bukan hotspot terpisah). Beberapa perangkat memakai MAC acak/private
  Wi-Fi sehingga perlu dicek ulang setelah terhubung.
- Blokir via MAC filter memutus akses lewat router, tetapi tidak memutus koneksi
  Wi-Fi itu sendiri; perangkat tetap bisa berada di jaringan lokal.

## Endpoint REST

Semua respons JSON `snake_case`. Error: `{"error": "...", "code": "..."}`.

| Method | Path | Keterangan |
|---|---|---|
| GET | `/healthz` | Cek server (`{"status":"ok"}`) |
| GET | `/api/v1/session` | Status sesi (`authenticated`, `has_credentials`, `cooldown_seconds`, `demo`, `router_url`) |
| POST | `/api/v1/login` | Body `{"username","password"}` → login 1x ke router |
| POST | `/api/v1/logout` | Hapus sesi & kredensial di memori server (tanpa memanggil router) |
| GET | `/api/v1/status` | Snapshot gabungan: `sampled_at`, `device`, `optical`, `wan`, `clients`, `wifi`, `ont`, `macfilter`, `errors` |
| GET | `/api/v1/device` | Info perangkat, CPU/memori, uptime |
| GET | `/api/v1/optical` | Redaman optik + statistik PON |
| GET | `/api/v1/wan` | `{"connections":[...],"count":n}` |
| GET | `/api/v1/clients` (alias `/api/v1/devices`) | `{"clients":[...],"count":n}` dengan `in_filter`, `blocked` |
| GET | `/api/v1/wifi` | SSID, counter, klien Wi-Fi |
| GET | `/api/v1/ont` | Status PON (`O5` = online) |
| GET | `/api/v1/macfilter` | `enabled`, `mode`, `entries` (token tidak pernah dikirim ke klien) |
| PUT | `/api/v1/macfilter` | Body `{"enabled"?:bool,"mode"?:"blacklist"\|"whitelist","confirm"?:bool}` |
| POST | `/api/v1/macfilter/entries/delete` | Body `{"domain":"InternetGatewayDevice.X_HW_Security.MacFilter.1"}` |
| POST | `/api/v1/devices/block` | Body `{"mac"}` atau `{"ip"}` atau `{"name"}`, opsional `"alias"` |
| POST | `/api/v1/devices/allow` | Sama seperti block |
| GET | `/api/v1/raw?path=/html/...` | Baca halaman router mentah (hanya prefix `/html/` dan `/CustomApp/`, tanpa `..`) untuk debug |
| GET | `/api/v1/history?limit=&since=` | Riwayat snapshot yang tersimpan (maks 2000, file `router-history.json`) |
| GET | `/api/v1/devices/new?since=` | Perangkat yang pertama kali terlihat sejak waktu tertentu |
| GET | `/api/v1/alerts` | Peringatan saat ini (LOS, sinyal lemah, WAN down) |
| GET | `/api/v1/export?resource=clients\|history` | Ekspor data (CSV/JSON) |
| GET | `/api/v1/notifications` | Konfigurasi notifikasi webhook |
| PUT | `/api/v1/notifications` | Ubah konfigurasi notifikasi (enabled, webhook_url, events, quiet_start, quiet_end) |
| POST | `/api/v1/notifications/test` | Kirim notifikasi uji ke webhook |
| GET | `/api/v1/router/ping` | Cek koneksi ke router (status, latensi) |

Kode status penting: `401 not_authenticated` / `login_failed`, `429 login_cooldown`
(dengan header `Retry-After`), `409 confirmation_required` / `mode_conflict`,
`400 invalid_mac` / `invalid_path`, `404 device_not_found`, `502 upstream_error` /
`router_http_error` / `not_applied`.

Contoh dengan curl (setelah login lewat dashboard, sesi tersimpan di server):

```bash
# Blokir perangkat berdasarkan IP (MAC dicari otomatis dari daftar klien)
curl -s -X POST http://127.0.0.1:8787/api/v1/devices/block \
  -H 'Content-Type: application/json' -d '{"ip":"192.168.100.132","alias":"HP Anak"}'

# Izinkan kembali
curl -s -X POST http://127.0.0.1:8787/api/v1/devices/allow \
  -H 'Content-Type: application/json' -d '{"mac":"5C:AA:FD:11:22:33"}'

# Aktifkan whitelist (hati-hati: perangkat lain langsung terblokir)
curl -s -X PUT http://127.0.0.1:8787/api/v1/macfilter \
  -H 'Content-Type: application/json' \
  -d '{"enabled":true,"mode":"whitelist","confirm":true}'
```

Bila belum ada sesi, endpoint data membalas 401. Login lewat UI, atau:

```bash
curl -s -X POST http://127.0.0.1:8787/api/v1/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"PASSWORD_ANDA"}'
```

## Login ke router

1. `POST /asp/GetRandCount.asp` → token sekali pakai.
2. `POST /login.cgi` pada **koneksi TCP yang sama** dengan form
   `UserName`, `PassWord` (base64), `Language`, `x.X_HW_Token` dan header
   `Cookie: Cookie=body:Language:english:id=-1`.
3. Router membalas `Set-Cookie: Cookie=sid=...`; cookie itu dipakai untuk request
   berikutnya.

Sesi yang kedaluwarsa (HTTP 403 atau halaman interstitial "Waiting..."/login)
memicu login ulang **satu kali** memakai kredensial di memori, lalu request diulang.
Jika masih gagal, API membalas 401. Tidak ada loop retry.

## Probe firmware

Beberapa firmware IndiHome berbeda path/format halamannya. Jika ada panel yang
kosong, jalankan:

```bash
ROUTER_USERNAME=admin ROUTER_PASSWORD=xxxx ./router-api probe
# atau: ./router-api probe   (membaca .env)
```

Perintah ini login satu kali lalu mencetak status HTTP, ukuran, dan cuplikan
setiap kandidat path (read-only). Gunakan `GET /api/v1/raw?path=...` untuk melihat
halaman lengkap. Path yang dicoba: `deviceinfo.asp`, `opticinfo.asp` (amp & ssmp),
`wan_list_cache_wan.asp`, `getwanlist.asp`, `ontstate.asp`, `macfilter.asp`,
`getuserdevinfo.asp`, `GetLanUserDevInfo.asp`, `wlan_list.asp`, `wlaninfo.asp`,
`getassociateddeviceinfo.asp`, `CustomApp/mainpage.asp`.

Catatan kompatibilitas yang sudah ditangani parser:

- Halaman router memakai `new Konstruktor('...')` dengan escape JS `\xHH`; parser
  mendekodenya dan mencari field secara adaptif.
- WAN: `WanPPP` 44 argumen (layout umum) + fallback heuristik untuk `WanIP`/layout
  lain; gabungan `wan_list_cache_wan.asp` dan `getwanlist.asp` (token `MainPageToken`).
- Klien: `stUserDevInfoPTVDF` (dua layout) dan fallback `USERDeviceNew`/`USERDevice`;
  baris duplikat per MAC digabung.
- Optik: `stOpticInfo` 16 argumen dan layout lama 7 argumen; `stStats` untuk counter.
- Wi-Fi: `stWlanInfo`/`stWlan` (24 argumen), `stPacketInfo`, `stAssociatedDevice`.
- MAC filter: `enableFilter`, `Mode`, `stMacFilter`, token hidden `id="hwonttoken"`.
  Query CGI `RequestFile=html/bbsp/macfilter/macfilter.asp` dikirim **tanpa**
  percent-encoding `/` (router 404 jika `%2F`).

## Frontend (React + Vite)

Dashboard ada di `ui/` (React 19, TypeScript, Vite 6, `lucide-react`; tanpa font
atau aset eksternal). Output build langsung ke `internal/web/dist` agar di-embed
oleh `internal/web/embed.go`:

```bash
cd ui
npm ci              # atau npm install
npm run build       # tsc --noEmit && vite build -> ../internal/web/dist
npm run dev         # dev server dengan proxy /api & /healthz ke 127.0.0.1:8787
```

Setelah `npm run build`, build ulang binary Go agar embed ikut terbarui:
`go build -o router-api ./cmd/router-api`.

Cara paling aman agar UI selalu memakai **hasil build React terbaru** adalah lewat
Makefile (atau `go generate ./internal/web`, yang menjalankan `npm run build`):

```bash
make ui       # npm ci + npm run build -> internal/web/dist
make build    # make ui, lalu go build -o router-api ./cmd/router-api
make demo     # make build, lalu jalankan server mode demo
make test     # go vet, go test, dan tsc --noEmit
```

## Pengembangan & tes

```bash
go vet ./...
go test ./...
go build ./...
cd ui && npm run build
```

Tes mencakup parser halaman router, login pada satu koneksi TCP (server tiruan),
cooldown & larangan auto-retry, refresh sesi, penulisan MAC filter (URL/query/form
persis), seluruh endpoint API dan semantik blacklist/whitelist, serta aset static
hasil build Vite (CSP, cache immutable, SPA fallback).

Struktur:

```
cmd/router-api/main.go          serve + probe
internal/config/config.go       env + .env loader
internal/huawei/js.go           ekstraksi `new Ctor(...)` & escape JS
internal/huawei/parse.go        parser halaman router
internal/huawei/client.go       login raw TCP + HTTP client + operasi MAC filter
internal/huawei/models.go       model JSON
internal/api/server.go          REST API + static handler
internal/api/demo.go            backend demo
internal/web/embed.go           embed internal/web/dist
internal/web/dist/              bundle React/Vite (di-embed)
ui/                             sumber React + TypeScript + Vite
```
