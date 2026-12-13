# Audit Antislop — StrukKu

Kontrak: skill `antislop-design` v3.0.0. Material visual yang diminta user:
**liquid glass** (permukaan translusen, backdrop blur, highlight tepi,
sudut membulat besar, bayangan lembut berlapis, elemen melayang di atas
latar berwarna). Bagian ini menjelaskan bagaimana liquid glass diterapkan
sebagai bahasa material yang berfungsi, bukan dekorasi slop.

## Liquid glass tanpa melanggar antislop

- **Latar bukan gradien ungu-biru generik.** Latar hijau tua solid
  (`#0a352e` → `#072620`, turunan brand hue keuangan `deep teal #0F766E`
  dari tabel domain antislop) dengan tekstur titik sangat halus dan dua
  sorotan cahaya emerald/amber redup. Panel kaca melayang di atasnya
  sehingga blur punya sesuatu untuk diburamkan — fungsi, bukan hiasan.
- **Panel kaca tetap terbaca.** Opasitas panel 0.82–0.92 di atas latar gelap
  menghasilkan permukaan terang dengan teks `#0f172a` (kontras jauh di atas
  4.5:1). Teks di atas latar langsung memakai `#f2f7f5`/`#cfe3dd` di atas
  hijau tua.
- **Highlight tepi seperti kaca**: border 1px `rgba(255,255,255,.65)`,
  `inset 0 1px 0` highlight atas, bayangan luar dua lapis. Radius skala:
  panel 28px, dropzone 20px, tombol/input 12–14px, badge pill (semantik).
- **Fallback**: `@supports not (backdrop-filter)` → panel solid `#f4faf8`.
  `prefers-reduced-transparency: reduce` → panel solid tanpa blur.
  `prefers-reduced-motion: reduce` → transisi dimatikan.
- **Navbar** adalah bar kaca dengan border dan bayangan (bukan glass
  melayang tanpa batas); tautan aktif ditandai warna brand + teks putih,
  bukan hanya warna (juga posisi/kontras).
- **Override tercatat**: `OVERRIDE: glassmorphism terbatas → liquid glass
  sebagai material utama [prose — keputusan desain eksplisit user]`.
  Aturan lain tetap berlaku penuh di bawah.

## Hasil audit

| Item | Status | Bukti |
| --- | --- | --- |
| C1 ungu/indigo tanpa brand asset | PASS | Tidak ada ungu; brand deep teal `#0f766e` (domain keuangan) |
| C2 gradien ungu/biru-cyan kanonis | PASS | Gradien hanya latar hijau tua + sorotan emerald/amber redup |
| H2/T2 teks gradien | PASS | Headline solid putih / `#0f172a` |
| C7 kontras body ≥ 4.5:1 | PASS | `#0f172a` di panel terang; `#f2f7f5` di `#0a352e`; muted `#3f5468` di panel |
| K6 aksen border-kiri ungu | PASS | Tidak ada |
| MO10 prefers-reduced-motion | PASS | Media query mematikan transisi/animasi di `globals.css` |
| T1 Inter untuk display+body | PASS | Display Bricolage Grotesque, body Inter |
| K1 grid 3-kolom identik | PASS | Dashboard asimetris 5/7 kolom; daftar transaksi berupa list |
| K3 hover scaling | PASS | Hover hanya warna/bayangan, 130ms |
| I1 emoji sebagai ikon | PASS | Ikon inline SVG satu gaya (receipt, upload, hapus) |
| B3 pill buttons di mana-mana | PASS | Tombol radius 14px; pill hanya badge status |
| N1 navbar glass melayang | OVERRIDE | Bar kaca berbatas + bayangan, keputusan liquid glass user (di atas) |
| Landmark semantik + lang | PASS | `header/nav/main/footer`, `lang="id"` di layout |
| Kontrol asli button/a | PASS | Dropzone `role=button` + keyboard Enter/Space; sisanya button/link |
| Dialog overlay | PASS | `<dialog>` native, tutup dengan Escape, backdrop blur |
| Label form | PASS | Semua input berlabel; item memakai aria-label per baris |
| Alt gambar | PASS | Preview struk ber-alt deskriptif |
| Focus state terlihat | PASS | `:focus-visible` outline amber 3px |
| Validasi form terekspos | PASS | `aria-invalid`, `role=alert`, pesan error/warning tekstual |
| Warna bukan satu-satunya indikator | PASS | Badge mode berisi teks; peringatan berupa teks, bukan hanya warna |
| Bukti/metrik karangan | PASS | `NO-PROOF`: tidak ada testimoni/metrik pemasaran; data contoh berlabel mode contoh |
| Sampel berlabel | PASS | Badge "Mode contoh — isi GEMINI_API_KEY untuk ekstraksi AI asli" |

**Kesimpulan: PASS** — 0 P0, 0 HIGH di luar override liquid glass yang
diminta eksplisit user dan didokumentasikan di atas.

## Referensi 21st.dev

Struktur/interaksi dropzone diadaptasi dari "File Dropzone"
(21st.dev/@joyco) dan "File Upload" (21st.dev/@anubra266): drag-over state,
preview, validasi tipe/ukuran, paste clipboard. Material, warna, dan kode
ditulis ulang dengan CSS tokens proyek; gaya bawaan komponen (Tailwind,
palet generik) tidak disalin. Atribusi lengkap di README.
