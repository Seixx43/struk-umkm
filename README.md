# StrukKu — Ekstraktor Struk untuk UMKM

**▶ Live demo: https://struk-umkm.vercel.app** — klik “Coba akun demo”
untuk masuk tanpa daftar (backend Go + PostgreSQL asli; ekstraksi struk
saat ini mode contoh berlabel).

Foto struk belanja, StrukKu mengubahnya menjadi catatan pengeluaran
terstruktur: merchant, tanggal, item, pajak, diskon, total, metode
pembayaran, dan kategori. Dibangun sebagai proyek portofolio full-stack:
**frontend Next.js + TypeScript → API Go → PostgreSQL**, dengan ekstraksi
AI Gemini vision yang bisa diganti provider-nya.

StrukKu adalah **SaaS multi-tenant**: akun pengguna, workspace per
bisnis, peran owner/admin/staff, undangan member via tautan token,
alur approval transaksi, budget per kategori, audit log, foto struk
tersimpan, antrean ekstraksi background, dan laporan bulanan PDF —
dengan isolasi data antar-workspace yang diuji otomatis, termasuk
terhadap PostgreSQL asli.

## Masalahnya

UMKM Indonesia mencatat pengeluaran dari struk kertas: bahan baku, kemasan,
transport, listrik. Rekap manual akhir bulan memakan waktu dan rawan selisih.
StrukKu memotong proses itu jadi: foto → periksa hasil bacaan → tersimpan
terkategori, siap diekspor CSV untuk pembukuan. Untuk tim, staff mencatat
pengeluaran dan owner/admin menyetujuinya sebelum masuk laporan — seperti
proses reimbursement sungguhan, bukan sekadar CRUD.

## Arsitektur

```
┌────────────────────┐   HTTP/JSON    ┌──────────────────────────────┐
│ Frontend           │ ─────────────► │ Backend Go (stdlib net/http) │
│ Next.js 15 (TSX)   │                │                              │
│ - Dashboard        │                │  httpapi → service → domain  │
│ - Upload + review  │                │  auth/RBAC, undangan,        │
│ - Member, budget   │                │  approval, budget, audit     │
│ - Audit log        │                │      │        │        │     │
└────────────────────┘                │  extractor worker  storage  │
                                      │      │        │        │     │
                                      └──────┼────────┼────────┼─────┘
                                             │        │        │
                                  ┌──────────▼──┐ ┌───▼─────┐ ┌▼────────────┐
                                  │ Gemini      │ │PostgreSQL│ │ Foto struk  │
                                  │ vision /    │ │  (pgx)   │ │ lokal / S3- │
                                  │ mode contoh │ │ jobs,    │ │ compatible  │
                                  │             │ │ invites  │ │ (SigV4)     │
                                  └─────────────┘ └──────────┘ └─────────────┘
```

### Kenapa Go untuk backend?

- **Binary tunggal**: deploy cukup satu file statis di image distroless,
  tanpa runtime dan dependency tree yang rapuh. Routing memakai stdlib
  `net/http` Go 1.22+ (method + pattern); dependency eksternal hanya
  driver PostgreSQL `pgx` dan `golang.org/x/crypto/bcrypt`.
- **Concurrency bawaan**: goroutine membuat API tetap ringan saat banyak
  upload bersamaan, tanpa konfigurasi worker.
- **Populer di perusahaan Indonesia**: Go adalah stack backend umum di
  startup dan perusahaan teknologi Indonesia, jadi relevan untuk portofolio
  magang/junior.

### Kenapa PostgreSQL?

Data transaksi bersifat relasional (transaksi ↔ item) dan butuh query
agregasi per bulan/kategori. PostgreSQL memberi integritas referensial
(FK cascade), tipe `DATE` dan `BIGINT` yang tepat, serta index untuk filter.
Skema di `backend/migrations/` (`0001_init.sql`, `0002_saas.sql`,
`0003_phase2.sql` untuk undangan, antrean ekstraksi, dan foto struk),
dijalankan otomatis saat server start (embed FS, tercatat di
`schema_migrations`, idempoten) — tanpa tool migrasi eksternal. Transaksi
lama dari sebelum ada akun dipindahkan migrasi 0002 ke workspace legacy
tanpa member (tidak bisa diakses lewat API) sampai operator database
menugaskannya manual ke workspace pengguna asli.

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
  repository in-memory, produksi memakai PostgreSQL. Semua query
  transaksi/budget/audit ter-scope `workspace_id`.
- **Auth sesi opaque**: password di-hash bcrypt; cookie `HttpOnly` berisi
  token acak 32 byte dan database hanya menyimpan hash SHA-256-nya, jadi
  kebocoran database tidak membocorkan sesi aktif. Login memakai pesan
  galat generik (email tak dikenal = password salah).
- **RBAC + approval**: owner mengelola member, owner/admin mereview
  transaksi dan mengelola budget/audit, staff mencatat. Transaksi staff
  mulai `pending`; transaksi owner/admin langsung `approved`. Statistik
  dan CSV hanya menghitung `approved`. Owner terakhir tidak bisa
  diturunkan perannya atau dihapus.
- **Isolasi tenant**: workspace aktif dikirim sebagai header
  `X-Workspace-ID` dan selalu divalidasi terhadap membership di server;
  ID milik workspace lain menjawab 404 persis seperti ID yang tidak ada.
  Ini diuji untuk list/get/update/delete/stats/CSV/budget.
- **CORS berkredensial**: origin harus cocok persis dengan `CORS_ORIGIN`
  (tidak pernah wildcard bersama cookie). Produksi cross-origin
  (Vercel → Render) memakai `COOKIE_SECURE=true` → cookie
  `SameSite=None; Secure`.
- **Undangan token**: owner/admin membuat tautan undangan sekali pakai
  (berlaku 7 hari); database hanya menyimpan hash SHA-256 token, token
  asli hanya tampil sekali saat dibuat. Penerima harus masuk dengan
  email yang diundang; token kedaluwarsa/sudah dipakai/dicabut ditolak,
  dan penerimaan atomik sehingga token yang sama tidak bisa dipakai dua
  kali walau diklik bersamaan.
- **Antrean ekstraksi**: upload tidak lagi menunggu AI di request yang
  sama. `POST /api/extract` menyimpan foto, membuat job, dan menjawab
  `202`; worker goroutine dalam proses backend mengklaim job
  (`FOR UPDATE SKIP LOCKED` di PostgreSQL, jadi banyak worker tidak
  memproses job yang sama), menjalankan extractor, dan menyimpan hasil
  untuk di-review. Job gagal bisa di-retry maksimal 3 percobaan.
- **Foto struk tersimpan**: abstraksi storage dengan driver lokal
  (`RECEIPT_STORAGE_DIR`) dan driver S3-compatible (SigV4, stdlib saja,
  mis. Cloudflare R2/Supabase Storage). Transaksi menyimpan salinan
  objeknya sendiri; unduhan foto ter-scope workspace dan kunci storage
  tidak pernah terekspos ke klien.
- **Laporan PDF stdlib**: generator PDF minimal tanpa dependency
  (Helvetica bawaan, multi-halaman, format `Rp1.500.000`), hanya
  transaksi approved pada bulan terpilih.
- **Frontend TypeScript strict** (`strict` + `noUncheckedIndexedAccess`,
  model API bertipe di `src/lib/types.ts`, nol `any`/`ts-ignore`), CSS
  biasa dengan design tokens — tanpa Tailwind. Material visual "liquid glass":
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
`backend` (menunggu postgres sehat, migrasi otomatis, seed demo aktif
secara default di compose lokal), `frontend`. Untuk ekstraksi AI asli,
isi `GEMINI_API_KEY` di `.env` (lihat `.env.example`) sebelum
`docker compose up`.

Akun demo publik (hanya bila `SEED_DEMO=true`): **demo@strukku.id /
demo12345**, workspace contoh berisi transaksi approved + pending dan
satu budget. Tombol "Masuk sebagai demo" ada di halaman masuk.

### Hanya frontend (mode data contoh, tanpa Docker)

```bash
cd frontend
npm install
npm run dev        # http://localhost:3000
```

Dari halaman masuk, pilih "Lihat data contoh tanpa login" untuk mode
data contoh berlabel demo: dashboard, transaksi, budget, dan upload
menampilkan data contoh yang tidak tersimpan di mana pun. Menyimpan,
menghapus, mereview, dan ekspor CSV membutuhkan akun + backend.

### Cara manual (dua terminal + PostgreSQL lokal)

Prasyarat: Go 1.23+, Node 20+, PostgreSQL 14+.

```bash
# Terminal 1 — backend
createdb strukku   # atau buat database lewat psql
cd backend
DATABASE_URL=postgres://strukku:strukku@localhost:5432/strukku?sslmode=disable \
SEED_DEMO=true go run ./cmd/server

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
   "Ekstraksi AI aktif".

Tanpa kunci, aplikasi berjalan dalam **mode contoh**: upload tetap
memvalidasi file, lalu mengembalikan struk contoh realistis untuk diedit
dan disimpan.

## API

Semua endpoint selain health dan auth membutuhkan cookie sesi +
header `X-Workspace-ID` yang membership-nya valid.

| Method | Endpoint | Keterangan |
| --- | --- | --- |
| GET | `/api/health` | Status + mode ekstraksi aktif |
| POST | `/api/auth/register` | Daftar + buat workspace pertama sebagai owner (201) |
| POST | `/api/auth/login` | Masuk; galat generik 401 |
| POST | `/api/auth/logout` | Keluar, sesi dibatalkan (204) |
| GET | `/api/auth/me` | Profil + daftar workspace & peran |
| GET/POST | `/api/workspaces` | Daftar / buat workspace |
| GET/POST | `/api/members` | Daftar member / tambah user terdaftar by email (owner) |
| PATCH/DELETE | `/api/members/{userId}` | Ubah peran / hapus member (owner; owner terakhir dilindungi) |
| POST | `/api/invites` | Buat undangan token 7 hari (owner/admin; admin tidak bisa memberi owner) |
| GET/DELETE | `/api/invites` · `/api/invites/{id}` | Daftar undangan pending / cabut (owner/admin) |
| POST | `/api/invites/accept` | Terima undangan dengan token (auth, email harus cocok) |
| POST | `/api/extract` | Multipart `file` (JPG/PNG/WebP ≤ 5MB) → job antre (202). 413/415 |
| GET | `/api/extract/jobs/{id}` | Status job + hasil ekstraksi saat done |
| POST | `/api/extract/jobs/{id}/retry` | Ulangi job gagal (pembuat/owner/admin, maks 3×) |
| GET | `/api/transactions/{id}/receipt` | Foto struk transaksi (ter-scope workspace) |
| GET | `/api/reports/monthly?month=YYYY-MM` | Laporan bulanan PDF (approved saja) |
| GET | `/api/transactions?month=&category=&q=&status=` | Daftar transaksi workspace aktif |
| GET | `/api/transactions?format=csv` | Ekspor CSV (approved saja) |
| POST | `/api/transactions` | Simpan transaksi (staff → pending, owner/admin → approved) |
| GET/PUT/DELETE | `/api/transactions/{id}` | Detail / ubah / hapus (ter-scope workspace) |
| POST | `/api/transactions/{id}/approve` | Setujui (owner/admin, dari pending) |
| POST | `/api/transactions/{id}/reject` | Tolak (owner/admin, dari pending) |
| GET | `/api/stats?month=YYYY-MM` | Total approved + pendingCount + per kategori |
| GET/POST | `/api/budgets?period=YYYY-MM` | Daftar / buat budget (tulis: owner/admin) |
| PUT/DELETE | `/api/budgets/{id}` | Ubah / hapus budget (owner/admin) |
| GET | `/api/budgets/summary?period=YYYY-MM` | Limit, belanja approved/pending, persen terpakai |
| GET | `/api/audit-logs` | Jejak perubahan workspace (owner/admin) |

## Struktur folder

```
backend/
  cmd/server/          entrypoint, baca env, migrasi, seed
  internal/domain/     model + validator + peringatan kewajaran
  internal/extractor/  interface Extractor, Gemini, Sample
  internal/repository/ interface, PostgreSQL (pgx), in-memory (test)
  internal/service/    auth, RBAC, undangan, antrean job + worker,
                       approval, budget, statistik, laporan, seed demo
  internal/storage/    foto struk: driver lokal + S3-compatible (SigV4)
  internal/pdfreport/  generator laporan PDF (stdlib)
  internal/httpapi/    handler, CORS, logging, error JSON
  migrations/          SQL berversi (embed ke binary)
frontend/
  src/app/             dashboard, login/register, upload, transaksi,
                       member, budget, audit
  src/components/      auth provider, topbar, dropzone+form edit, daftar
  src/lib/             klien API bertipe + model types + data contoh
docker-compose.yml
docs/AUDIT.md          audit desain antislop
```

## Test

```bash
cd backend && go vet ./... && go test ./...
# Uji integrasi PostgreSQL asli (opsional):
TEST_DATABASE_URL=postgres://... go test ./internal/repository/ -run TestPostgresIntegration -v
cd frontend && npm run lint && npm run typecheck && npm run build
```

CI GitHub Actions (`.github/workflows/ci.yml`) menjalankan go vet +
go test (termasuk uji integrasi + end-to-end terhadap service container
PostgreSQL 16) dan lint + typecheck + build frontend pada setiap
push/PR. Test mencakup register/login/logout/me, RBAC staff, isolasi
lintas workspace, undangan (kedaluwarsa, pakai ulang, email beda,
cabut), siklus job ekstraksi + retry + klaim konkuren, foto struk,
laporan PDF, efek approval ke statistik/CSV, ringkasan budget, seed
demo idempoten, dan konfigurasi CORS/cookie produksi. Uji end-to-end
PostgreSQL asli menjalankan alur penuh: register → undangan → upload
job → approval → budget → CSV/PDF → unduh foto → penolakan lintas
workspace.

## Referensi komponen

Pola interaksi dropzone upload (drag & drop, preview gambar, validasi
tipe/ukuran, paste dari clipboard) diadaptasi dari komponen
**"File Dropzone"** di [21st.dev](https://21st.dev/@joyco/components/file-dropzone)
dan **"File Upload"** di
[21st.dev](https://21st.dev/@anubra266/components/file-upload-1/upload-with-paste).
Kode tidak disalin; struktur/interaksinya diterapkan ulang dengan CSS
design tokens proyek ini (liquid glass) mengikuti kontrak antislop-design —
tanpa Tailwind, tanpa gradien ungu, tanpa glassmorphism dekoratif tanpa fungsi.

## Batasan jujur & roadmap

- Deploy publik adalah langkah terakhir dan belum dijalankan;
  konfigurasi Vercel + Render + Neon siap di `docs/DEPLOY.md` (butuh
  login pemilik repo di tiga layanan).
- Ekstraksi AI asli butuh `GEMINI_API_KEY`; tanpa kunci, mode contoh
  berlabel yang berjalan.
- Di Render free, filesystem bersifat ephemeral: foto struk dengan
  driver lokal akan hilang saat service restart. Produksi sebaiknya
  mengisi `S3_*` (S3-compatible) — lihat `docs/DEPLOY.md`.
- Gambar asli milik job ekstraksi tidak dihapus otomatis (retensi
  belum diatur); menghapus transaksi menghapus salinan fotonya.
- Worker berjalan dalam proses backend yang sama (bukan layanan
  antrean terpisah) — cukup untuk skala portofolio/UMKM kecil, dan
  klaim job-nya aman bila backend diskalakan ke beberapa instance.
- Provider ekstraksi alternatif (OCR lokal) bisa ditambah di belakang
  interface yang sama.
