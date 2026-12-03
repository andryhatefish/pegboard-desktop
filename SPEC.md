# LofiDesk — Technical Specification

## 1. Overview
Aplikasi desktop dashboard produktivitas lokal bergaya **Retro Pegboard** untuk Windows 11 yang dijalankan sebagai live wallpaper interaktif melalui Lively Wallpaper (`http://127.0.0.1:4820`).

## 2. Hard Constraints
- **Zero External Dependencies (Backend):** Go 1.22+ standard library only (`net/http`, `embed`, `encoding/json`, dll).
- **Zero Build Step / Zero `node_modules` (Frontend):** Pure HTML5, CSS3 (CSS Variables + CSS Grid), dan Vanilla JavaScript.
- **Single Silent Binary:** Dapat di-compile menjadi 1 file `.exe` tanpa jendela CMD berkedip:
  `go build -ldflags="-s -w -H windowsgui" -o lofidesk.exe .`
- **Dev & Prod Friendly:** Embed folder `web/` ke binary via `//go:embed web/*`, namun jika folder `web/` ada di sebelah executable, serve langsung dari disk agar mudah dimodifikasi.
- **Google Drive for Desktop Safe:** Semua penulisan JSON wajib menggunakan *atomic write* (tulis ke `.tmp` lalu rename dengan retry singkat).
- **Hemat Daya:** Tidak ada loop animasi JS berat atau timer yang mewajibkan Lively "Keep running" saat aplikasi lain fullscreen.

## 3. Konfigurasi & Penyimpanan Data
- `settings.json` (di sebelah executable, dibuat otomatis jika belum ada):
  ```json
  { "port": 4820, "data_dir": "data" }
  ```
  `data_dir` mendukung path relatif maupun absolut (contoh: `G:\\My Drive\\LofiDesk\\data`).
- File di dalam `data_dir`:
  - `config.json`: `{ calendars: [{ id, name, url, color }] }`
  - `todos.json`: `[{ id, text, done, priority: "high"|"normal"|"low", createdAt }]`
  - `notes.json`: `[{ id, title, body, color: "amber"|"peach"|"sage"|"cream", updatedAt }]`

## 4. Backend API Contract (`127.0.0.1:4820`)
- `GET /api/state` — Mengembalikan `{ config, todos, notes, events, lastSync, syncErrors, dataDir }`.
- `PUT /api/config` — Simpan `config.json`; jika daftar kalender berubah, langsung trigger sync.
- `PUT /api/todos` — Simpan `todos.json`.
- `PUT /api/notes` — Simpan `notes.json`.
- `POST /api/calendar/sync` — Paksa sinkronisasi semua URL iCal dan kembalikan state terbaru.

### iCal Sync Engine
- Tarik multi-kalender dari Google Calendar Secret iCal URL (`.ics`) di background tiap 10 menit (plus saat startup).
- Parse RFC 5545 (termasuk line unfolding, `SUMMARY`, `LOCATION`, `DTSTART`/`DTEND` all-day/UTC/TZID, dan ekspansi `RRULE`: `DAILY`, `WEEKLY` dengan `BYDAY`, `MONTHLY`, `YEARLY`, `INTERVAL`, `COUNT`, `UNTIL`).
- Window agenda: -1 bulan s.d. +3 bulan dari hari ini, diurutkan kronologis.

## 5. UI Layout & Interaksi (Retro Pegboard)
- **Responsive Multi-Resolution Grid:** Layout papan pegboard kuning mustard penuh layar dengan *safe-area* bawah agar tidak terpotong Taskbar Windows 11.
  1. **Header Atas:** Pill tanggal + jam digital retro + rak ilustrasi props + tombol pengaturan (⚙).
  2. **Kolom Kiri:** Clipboard To-Do List (`to-do`, prioritas 3 level, klik centang, hapus dengan Undo, bersihkan selesai).
  3. **Kolom Tengah-Kiri:** Polaroid gantung + Sticky Notes berselotip dalam grid 2 kolom (4 pilihan warna, auto-save debounce ~550ms) + Kartu Quote interaktif + Kartu Progress harian (tugas beres, tugas tersisa, agenda hari ini).
  4. **Kolom Tengah-Kanan:** Kalender Dinding Retro header pink + daftar Agenda Google Calendar.
  5. **Kolom Kanan:** Zona **Apps & Folders** (area khusus menaruh ikon aplikasi & folder Desktop Windows) + Jendela langit retro.
  6. **Rak Bawah:** Papan kayu + Kucing Kaliko interaktif.
- **Settings Modal:** Kelola daftar URL iCal + nama + warna, dan tampilkan path `data_dir` aktif.
