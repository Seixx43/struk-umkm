# Deploy StrukKu versi penuh (gratis) — konfigurasi siap, belum dijalankan

Disiapkan 25 Desember 2026 atas pilihan pemilik repo: konfigurasi dulu,
deploy nanti. Tidak ada layanan yang sudah dibuat dan tidak ada biaya.

## Susunan

| Bagian | Layanan | Konfigurasi di repo |
| --- | --- | --- |
| Frontend Next.js | Vercel Hobby | `frontend/vercel.json`, root directory `frontend` |
| Backend Go | Render free web service (Docker) | `render.yaml`, root `backend`, health check `/api/health` |
| PostgreSQL | Neon Free | tidak ada berkas; connection string masuk sebagai secret |

Kode tidak perlu diubah: backend membaca `PORT` dan `DATABASE_URL`,
migrasi (termasuk `0002_saas.sql`) jalan otomatis saat start, frontend
membaca `NEXT_PUBLIC_API_URL`. Karena frontend dan backend beda origin,
cookie sesi cross-origin membutuhkan `CORS_ORIGIN` + `COOKIE_SECURE`
di bawah ini — tanpa keduanya login akan gagal di browser.

## Environment variable (diisi saat deploy, jangan commit nilainya)

Backend (Render):
- `DATABASE_URL` — wajib, connection string Neon (dengan `sslmode=require`).
- `GEMINI_API_KEY` — opsional; kosong = mode contoh berlabel.
- `GEMINI_MODEL` — sudah diisi `gemini-2.5-flash` di `render.yaml`.
- `CORS_ORIGIN` — wajib di produksi: URL Vercel persis, contoh
  `https://strukku.vercel.app` (tanpa garis miring akhir). Diisi manual
  setelah URL Vercel diketahui; bisa beberapa origin dipisah koma.
- `COOKIE_SECURE` — sudah `true` di `render.yaml` (cookie sesi menjadi
  `SameSite=None; Secure` untuk cross-origin HTTPS).
- `SEED_DEMO` — sudah `true` di `render.yaml`: membuat akun demo publik
  demo@strukku.id / demo12345 dengan workspace contoh. Ubah ke `false`
  bila demo publik tidak diinginkan.

Frontend (Vercel):
- `NEXT_PUBLIC_API_URL` — URL publik backend Render, contoh
  `https://strukku-api.onrender.com` (tanpa garis miring di akhir).

## Urutan deploy nanti

1. Buat proyek Neon Free, salin connection string-nya.
2. Di Render, buat Blueprint dari repo ini (`render.yaml` terbaca otomatis),
   isi `DATABASE_URL` dan (opsional) `GEMINI_API_KEY`, lalu deploy.
   Cek `https://<url-render>/api/health` menjawab OK.
3. Di Vercel, import repo ini dengan root directory `frontend`,
   isi `NEXT_PUBLIC_API_URL` dengan URL Render, lalu deploy.
4. Isi `CORS_ORIGIN` di Render dengan URL Vercel hasil langkah 3,
   lalu redeploy backend agar cookie sesi diterima browser.
5. Verifikasi end-to-end di link publik: masuk sebagai demo
   (demo@strukku.id), upload struk contoh, simpan, setujui transaksi
   pending, cek dashboard berubah, export CSV — memastikan benar-benar
   menulis ke database, bukan mode data contoh.

## Catatan jujur batas gratis

- Render free tidur setelah 15 menit idle; request pertama bangun
  sekitar 1 menit. Frontend tetap terbuka instan.
- Neon Free: 1 GB storage, compute tidur setelah 5 menit idle.
- Vercel Hobby hanya untuk penggunaan personal/non-komersial.
- Kuota gratis habis = layanan berhenti sementara, bukan tagihan.
  Tidak ada upgrade berbayar tanpa persetujuan pemilik repo.
