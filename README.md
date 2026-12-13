# StrukKu — Ekstraktor Struk untuk UMKM

Foto struk belanja, StrukKu mengubahnya menjadi catatan pengeluaran
terstruktur: merchant, tanggal, item, pajak, diskon, total, metode
pembayaran, dan kategori. Dibangun sebagai proyek portofolio full-stack:
**frontend Next.js (JavaScript) → API Go → PostgreSQL**, dengan ekstraksi
AI Gemini vision yang bisa diganti provider-nya.

## Masalahnya

UMKM Indonesia mencatat pengeluaran dari struk kertas: bahan baku, kemasan,
transport, listrik. Rekap manual akhir bulan memakan waktu dan rawan selisih.
StrukKu memotong proses itu jadi: foto → periksa hasil bacaan → tersimpan
terkategori, siap diekspor CSV untuk pembukuan.

## Arsitektur

```
┌────────────────────┐   HTTP/JSON    ┌──────────────────────────────┐
│ Frontend           │ ─────────────► │ Backend Go (stdlib net/http) │
│ Next.js 15 (JSX)   │                │                              │
│ - Dashboard        │                │  httpapi → service → domain  │
│ - Upload + edit    │                │      │            │          │
│ - Transaksi        │                │  extractor    repository     │
└────────────────────┘                └──────┬────────────┬──────────┘
                                             │            │
                                  ┌──────────▼───┐  ┌─────▼────────┐
                                  │ Gemini vision│  │ PostgreSQL   │
                                  │ (free tier)  │  │ (pgx)        │
                                  │ atau mode    │  │ transactions │
                                  │ contoh       │  │ + items      │
                                  └──────────────┘  └──────────────┘
```

### Kenapa Go untuk backend?

- **Binary tunggal**: deploy cukup satu file statis di image distroless,
  tanpa runtime dan dependency tree yang rapuh. Routing memakai stdlib
  `net/http` Go 1.22+ (method + pattern), satu-satunya dependency eksternal
  adalah driver PostgreSQL `pgx`.
- **Concurrency bawaan**: goroutine membuat API tetap ringan saat banyak
  upload bersamaan, tanpa konfigurasi worker.
- **Populer di perusahaan Indonesia**: Go adalah stack backend umum di
  startup dan perusahaan teknologi Indonesia, jadi relevan untuk portofolio
  magang/junior.

### Kenapa PostgreSQL?

Data transaksi bersifat relasional (transaksi ↔ item) dan butuh query
agregasi per bulan/kategori. PostgreSQL memberi integritas referensial
(FK cascade), tipe `DATE` dan `BIGINT` yang tepat, serta index untuk filter.
Skema di `backend/migrations/0001_init.sql`, dijalankan otomatis saat server
start (embed FS, tercatat di `schema_migrations`, idempoten) — tanpa tool
migrasi eksternal.

### Keputusan teknis

- **Provider pattern untuk ekstraksi** (`internal/extractor`): interface
  `Extractor` dengan dua implementasi — `Gemini` (vision API, output JSON
  divalidasi ketat sebelum masuk domain) dan `Sample` (mode contoh realistis
  saat `GEMINI_API_KEY` kosong, supaya aplikasi bisa didemo penuh tanpa
  biaya). UI menampilkan badge mode secara jujur.
- **Uang integer rupiah** di semua lapisan (Go `int64`, PostgreSQL `BIGINT`,
  JSON number bulat). Float untuk uang mengundang galat pembulatan.
- **Validasi total**: hasil ekstraksi diperiksa kewajarannya
  (item + pajak − diskon vs total dengan toleransi pembulatan, tanggal masuk
  akal, total > 0) dan peringatannya ditampilkan di form edit. User selalu
  mengonfirmasi sebelum data tersimpan.
- **Repository interface**: handler/service tidak tahu SQL; unit test memakai
  repository in-memory, produksi memakai PostgreSQL.
- **Frontend JavaScript (JSX)** dengan JSDoc untuk bentuk data API, CSS biasa
  dengan design tokens — tanpa Tailwind. Material visual "liquid glass":
  panel kaca translusen di atas latar hijau tua, kontras teks tetap ≥ 4.5:1,
  fallback solid untuk browser tanpa `backdrop-filter` dan untuk
  `prefers-reduced-transparency`.

## Menjalankan

### Cara tercepat: Docker Compose

```bash
docker compose up --build
# Frontend  http://localhost:3000
# API Go    http://localhost:8080/api/health
```

Tiga service: `postgres` (16-alpine, volume persisten, healthcheck),
`backend` (menunggu postgres sehat, migrasi + seed otomatis),
`frontend`. Untuk ekstraksi AI asli, isi `GEMINI_API_KEY` di `.env`
(lihat `.env.example`) sebelum `docker compose up`.

### Hanya frontend (mode demo, tanpa Docker)

```bash
cd frontend
npm install
npm run dev        # http://localhost:3000
```

Bila backend tidak terjangkau, frontend otomatis masuk mode demo
berlabel jelas: dashboard dan daftar transaksi menampilkan data contoh
yang sama dengan seed backend, dan upload menampilkan hasil ekstraksi
contoh. Menyimpan, menghapus, dan ekspor CSV tetap membutuhkan backend.

### Cara manual (dua terminal + PostgreSQL lokal)

Prasyarat: Go 1.23+, Node 20+, PostgreSQL 14+.

```bash
# Terminal 1 — backend
createdb strukku   # atau buat database lewat psql
cd backend
DATABASE_URL=postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable \
  go run ./cmd/server

# Terminal 2 — frontend
cd frontend
npm install
npm run dev        # http://localhost:3000
```

> Di mesin pengembangan proyek ini, Go 1.27.5 dipasang lokal di
> `~/workspace/tools/go1.27.5/bin/go` karena belum ada Go sistem.

### Mengaktifkan Gemini free tier

1. Buat kunci gratis di <https://aistudio.google.com/apikey>.
2. Set `GEMINI_API_KEY=<kunci>` pada environment backend
   (opsional `GEMINI_MODEL`, default `gemini-2.5-flash`).
3. Restart backend. Badge di dashboard berubah menjadi
   "Ekstraksi AI aktif (Gemini)".

Tanpa kunci, aplikasi berjalan dalam **mode contoh**: upload tetap
memvalidasi file, lalu mengembalikan struk contoh realistis untuk diedit
dan disimpan.

## API

| Method | Endpoint | Keterangan |
| --- | --- | --- |
| GET | `/api/health` | Status + mode ekstraksi aktif |
| POST | `/api/extract` | Multipart `file` (JPG/PNG/WebP ≤ 5MB) → hasil ekstraksi + peringatan. 413 bila terlalu besar, 415 bila tipe tidak didukung |
| GET | `/api/transactions?month=&category=&q=` | Daftar transaksi terfilter |
| GET | `/api/transactions?format=csv` | Ekspor CSV |
| POST | `/api/transactions` | Simpan transaksi terkonfirmasi (201; 400 bila validasi gagal) |
| GET | `/api/transactions/{id}` | Detail transaksi (404 bila tidak ada) |
| DELETE | `/api/transactions/{id}` | Hapus transaksi (204) |
| GET | `/api/stats?month=YYYY-MM` | Total + rincian per kategori |

## Struktur folder

```
backend/
  cmd/server/          entrypoint, baca env, migrasi, seed
  internal/domain/     model + validator + peringatan kewajaran
  internal/extractor/  interface Extractor, Gemini, Sample
  internal/repository/ interface, PostgreSQL (pgx), in-memory (test)
  internal/service/    logika aplikasi, statistik, seed
  internal/httpapi/    handler, CORS, logging, error JSON
  migrations/          SQL berversi (embed ke binary)
frontend/
  src/app/             dashboard, upload, transaksi, detail
  src/components/      dropzone+form edit, daftar, dialog hapus
  src/lib/             klien API + format rupiah/tanggal
docker-compose.yml
docs/AUDIT.md          audit desain antislop
```

## Test

```bash
cd backend && go vet ./... && go test ./...
# Uji integrasi PostgreSQL asli (opsional):
TEST_DATABASE_URL=postgres://... go test ./internal/repository/ -run TestPostgresIntegration -v
cd frontend && npm run lint && npm run build
```

## Referensi komponen

Pola interaksi dropzone upload (drag & drop, preview gambar, validasi
tipe/ukuran, paste dari clipboard) diadaptasi dari komponen
**"File Dropzone"** di [21st.dev](https://21st.dev/@joyco/components/file-dropzone)
dan **"File Upload"** di
[21st.dev](https://21st.dev/@anubra266/components/file-upload-1/upload-with-paste).
Kode tidak disalin; struktur/interaksinya diterapkan ulang dengan CSS
design tokens proyek ini (liquid glass) mengikuti kontrak antislop-design —
tanpa Tailwind, tanpa gradien ungu, tanpa glassmorphism dekoratif tanpa fungsi.

## Roadmap

- Autentikasi multi-user (satu akun per UMKM) dan isolasi data per tenant.
- Export laporan bulanan PDF dan rekap per kategori untuk pajak.
- Provider ekstraksi alternatif (OCR lokal) di belakang interface yang sama.
- Pengingat anggaran per kategori.
