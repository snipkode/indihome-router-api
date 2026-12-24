# TODO — Fitur Tambahan (IndiHome Router API)

Daftar ide fitur lanjutan. Urutan = prioritas (atas = lebih mudah/aman).

## Fase 1 — Pemantauan & riwayat (read-only, aman)
- [x] Simpan snapshot berkala (setiap 15 detik) ke file JSON lokal (`router-history.json`)
- [x] Endpoint riwayat: `/api/v1/history?limit=&since=` (snapshot lengkap)
- [x] Endpoint daftar perangkat baru terhubung sejak waktu tertentu: `/api/v1/devices/new?since=`
- [x] Peringatan sinyal optik lemah / LOS + WAN down: `/api/v1/alerts`
- [x] Ekspor data ke CSV: `/api/v1/export?resource=clients` (juga `history`)

## Fase 2 — Notifikasi
- [x] Webhook ke URL saat kejadian (perangkat baru, internet/WAN down, LOS/sinyal lemah)
- [x] Endpoint konfigurasi notifikasi: `GET/PUT /api/v1/notifications`, tes: `POST /api/v1/notifications/test`
- [x] Mode "quiet hours" untuk notifikasi

## Fase 3 — Kontrol orang tua / jadwal
- [ ] Blokir/izinkan perangkat berdasarkan jam (jadwal harian)
- [ ] Profil kelompok perangkat + jadwal
- [ ] Batas waktu penggunaan harian per perangkat
- [ ] Endpoint CRUD jadwal: `/api/v1/schedules`

## Fase 4 — Pengaturan jaringan (jika firmware mendukung)
- [ ] Ganti SSID dan password Wi-Fi (butuh endpoint CGI spesifik firmware)
- [ ] Nyalakan/matikan Wi-Fi 2.4G/5G, atur channel
- [ ] Wi-Fi tamu (SSID terpisah)
- [ ] Reservasi IP (DHCP static lease)
- [ ] Pengaturan DNS
- [ ] Port forwarding / virtual server
- [ ] Prioritas bandwidth (QoS) per perangkat

> Catatan: fitur fase 4 belum diimplementasikan karena membutuhkan perintah router yang berbeda tiap firmware. Gunakan `probe` + `/api/v1/raw` untuk menemukan endpoint, lalu tambahkan client method khusus.

## Fase 5 — Operasional router
- [ ] Reboot router (dengan konfirmasi) (endpoint firmware spesifik)
- [ ] Cek/unduh pembaruan firmware
- [ ] Backup & pulihkan konfigurasi
- [x] Cek koneksi ke router: `GET /api/v1/router/ping`
- [ ] Alat diagnostik: ping, traceroute, cek DNS (di sisi router)

## Fase 6 — Akses & integrasi
- [x] Autentikasi API (API key) opsional via `API_KEY` + header `X-API-Key` / `Authorization: Bearer`
- [ ] Multi-pengguna (admin/viewer)
- [x] Webhook generik (sudah ada di fase 2)
- [ ] Aplikasi mobile (manfaatkan REST yang sudah ada)
- [ ] Mode remote via tunnel (dengan peringatan keamanan)

## Catatan keamanan
- Setiap fitur yang mengubah konfigurasi router butuh konfirmasi + verifikasi seperti MAC filter.
- Firmware berbeda-beda: gunakan `probe` untuk memastikan endpoint tersedia.
- Jaga prinsip: hanya localhost, kredensial di memori, cooldown login, tidak auto-retry berlebihan.
