# LofiDesk (Retro Pegboard)

Dashboard produktivitas desktop lokal bergaya **Retro Pegboard** untuk Windows 11 yang berjalan sebagai live wallpaper interaktif melalui **Lively Wallpaper** (`http://127.0.0.1:4820`).

## Fitur Utama
- **Arsitektur Localhost Ringan:** Single binary Go (`lofidesk.exe`, tanpa jendela CMD, tanpa `node_modules`).
- **Penyimpanan Aman (Atomic Write):** Semua To-Do, Sticky Notes, dan konfigurasi langsung tersimpan ke file JSON lokal (`todos.json`, `notes.json`, `config.json`) dengan *atomic write + retry* agar aman disinkronkan via Google Drive for Desktop.
- **Google Calendar Sync (iCal):** Mendukung banyak kalender sekaligus dengan warna berbeda, event seharian, zona waktu lokal/TZID, serta jadwal berulang (`DAILY`, `WEEKLY` + `BYDAY`, `MONTHLY`, `YEARLY`).
- **Retro Pegboard Full-Screen:**
  - Header tanggal + jam digital retro + rak kayu dekoratif.
  - **Clipboard To-Do List** dengan prioritas 3 level dan Undo hapus.
  - **Polaroid Gantung + Sticky Notes Berselotip** (4 warna pastel, auto-save).
  - **Kartu Quote** interaktif & **Kartu Progress** harian (tugas beres, tersisa, agenda hari ini).
  - **Kalender Dinding Retro** + Agenda Google Calendar.
  - **Zona Apps & Folders** di kanan atas untuk menaruh ikon aplikasi & folder Desktop Windows.
  - **Kucing Kaliko** di rak bawah + Jendela langit retro.

## Cara Build & Pakai

1. **Build binary:**
   ```powershell
   .\build.ps1
   ```
2. **Jalankan & Uji:**
   Klik dua kali `lofidesk.exe`, lalu buka `http://127.0.0.1:4820` di browser.
3. **Auto-Start Windows (Opsional):**
   ```powershell
   .\install-startup.ps1
   ```
4. **Sinkron ke Google Drive for Desktop (Opsional):**
   - Buat folder misal `G:\My Drive\LofiDesk\data` dan atur **Available offline**.
   - Edit `settings.json` di sebelah `lofidesk.exe`:
     ```json
     {
       "port": 4820,
       "data_dir": "G:\\My Drive\\LofiDesk\\data"
     }
     ```
   - Restart `lofidesk.exe`.
5. **Pasang di Lively Wallpaper:**
   - Tambahkan URL `http://127.0.0.1:4820`.
   - Di **Lively Settings → Wallpaper → Wallpaper Input**, pilih **Keyboard** agar To-Do dan Sticky Notes bisa langsung diketik.
   - Di **Performance**, biarkan default **Pause** saat aplikasi fullscreen agar hemat baterai dan CPU/GPU.
