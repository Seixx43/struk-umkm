# Deploy StrukKu versi penuh (gratis) — langkah terakhir, belum dijalankan

Atas pilihan pemilik repo (30 Desember 2026): semua fitur diselesaikan
dulu, deploy adalah langkah terakhir. Tidak ada layanan yang sudah
dibuat dan tidak ada biaya.

## Susunan

| Bagian | Layanan | Konfigurasi di repo |
| --- | --- | --- |
| Frontend Next.js | Vercel Hobby | `frontend/vercel.json`, root directory `frontend` |
| Backend Go | Render free web service (Docker) | `render.yaml`, root `backend`, health check `/api/health` |
| PostgreSQL | Neon Free | tidak ada berkas; connection string masuk sebagai secret |

Kode tidak perlu diubah: backend membaca `PORT` dan `DATABASE_URL`,
migrasi (termasuk `0002_saas.sql` dan `0003_phase2.sql`) jalan otomatis saat start, frontend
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
- `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`,
  `S3_REGION` — penyimpanan foto struk S3-compatible (mis. Cloudflare
  R2 free / Supabase Storage). Sangat disarankan diisi: filesystem
  Render free bersifat ephemeral, jadi foto dengan driver lokal hilang
  saat service restart. Kosong = driver lokal sementara.
- `WORKER_ENABLED` / `WORKER_POLL_MS` — worker antrean ekstraksi dalam
  proses backend (sudah `true` / `500` di `render.yaml`).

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
   (demo@strukku.id), upload struk contoh (job antre → selesai),
   simpan, setujui transaksi pending, cek dashboard berubah, foto
   struk tampil di detail, export CSV dan PDF, buat tautan undangan
   dan terima dengan akun kedua — memastikan benar-benar menulis ke
   database, bukan mode data contoh.

## Checklist pra-deploy

- [ ] CI hijau (backend + PostgreSQL integration, frontend
      lint/typecheck/build) — file `.github/workflows/ci.yml` harus
      sudah ada di GitHub (ditambahkan manual lewat web bila aplikasi
      integrasi tidak punya izin workflow).
- [ ] Akun Neon, Render, Vercel siap login (pemilik repo).
- [ ] Bucket S3-compatible untuk foto struk dibuat + access key siap
      (atau terima risiko foto hilang di filesystem ephemeral).
- [ ] `GEMINI_API_KEY` siap bila ingin ekstraksi AI asli; tanpa itu
      mode contoh berlabel.
- [ ] Keputusan `SEED_DEMO` (demo publik demo@strukku.id) ya/tidak.

## Catatan jujur batas gratis

- Render free tidur setelah 15 menit idle; request pertama bangun
  sekitar 1 menit. Frontend tetap terbuka instan.
- Neon Free: 1 GB storage, compute tidur setelah 5 menit idle.
- Vercel Hobby hanya untuk penggunaan personal/non-komersial.
- Kuota gratis habis = layanan berhenti sementara, bukan tagihan.
  Tidak ada upgrade berbayar tanpa persetujuan pemilik repo.
