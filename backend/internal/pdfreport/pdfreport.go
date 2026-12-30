// Package pdfreport membuat laporan bulanan PDF dengan generator
// minimal murni stdlib (tanpa dependensi): objek PDF ditulis manual,
// content stream TIDAK dikompresi supaya isinya bisa diperiksa test
// dan alat debug. Font Helvetica bawaan PDF (WinAnsiEncoding),
// cukup untuk teks Bahasa Indonesia.
package pdfreport

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

var monthNames = []string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

var categoryLabels = map[domain.Category]string{
	domain.CategoryBahanBaku:   "Bahan baku",
	domain.CategoryKemasan:     "Kemasan",
	domain.CategoryTransport:   "Transport",
	domain.CategoryListrikAir:  "Listrik & air",
	domain.CategorySewa:        "Sewa",
	domain.CategoryGaji:        "Gaji",
	domain.CategoryPemasaran:   "Pemasaran",
	domain.CategoryPeralatan:   "Peralatan",
	domain.CategoryOperasional: "Operasional",
	domain.CategoryLainnya:     "Lainnya",
}

// FormatRupiah: 1500000 -> "Rp1.500.000".
func FormatRupiah(amount domain.Rupiah) string {
	negative := amount < 0
	if negative {
		amount = -amount
	}
	digits := strconv.FormatInt(amount, 10)
	var grouped strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteByte('.')
		}
		grouped.WriteRune(digit)
	}
	if negative {
		return "-Rp" + grouped.String()
	}
	return "Rp" + grouped.String()
}

// PeriodLabel: "2026-12" -> "Desember 2026".
func PeriodLabel(month string) string {
	parsed, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return fmt.Sprintf("%s %d", monthNames[int(parsed.Month())], parsed.Year())
}

func dateLabel(generatedAt time.Time) string {
	return fmt.Sprintf("%d %s %d %02d:%02d",
		generatedAt.Day(), monthNames[int(generatedAt.Month())], generatedAt.Year(),
		generatedAt.Hour(), generatedAt.Minute())
}

// A4 dalam point.
const (
	pageWidth   = 595
	pageHeight  = 842
	margin      = 48
	rowHeight   = 16
	rowsPerPage = 36
)

// Kolom tabel: tanggal | merchant | kategori | total (rata kanan).
const (
	colDate     = margin
	colMerchant = margin + 78
	colCategory = margin + 300
	colTotalEnd = pageWidth - margin
)

// Generate merender laporan satu bulan. transactions diasumsikan
// sudah tersaring (approved, bulan yang sama, satu workspace);
// diurutkan tanggal naik di sini. Banyak baris -> banyak halaman,
// header tabel diulang tiap halaman.
func Generate(workspaceName, month string, transactions []domain.Transaction, generatedAt time.Time) []byte {
	sorted := make([]domain.Transaction, len(transactions))
	copy(sorted, transactions)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Date != sorted[j].Date {
			return sorted[i].Date < sorted[j].Date
		}
		return sorted[i].Merchant < sorted[j].Merchant
	})

	var grandTotal domain.Rupiah
	for _, tx := range sorted {
		grandTotal += tx.Total
	}

	pages := paginate(sorted)
	contents := make([]string, len(pages))
	for i, rows := range pages {
		contents[i] = renderPage(workspaceName, month, rows,
			i == 0, i == len(pages)-1, grandTotal, len(sorted),
			i+1, len(pages), generatedAt)
	}
	return assemble(contents)
}

func paginate(transactions []domain.Transaction) [][]domain.Transaction {
	if len(transactions) == 0 {
		return [][]domain.Transaction{{}}
	}
	var pages [][]domain.Transaction
	for start := 0; start < len(transactions); start += rowsPerPage {
		end := start + rowsPerPage
		if end > len(transactions) {
			end = len(transactions)
		}
		pages = append(pages, transactions[start:end])
	}
	return pages
}

func renderPage(workspaceName, month string, rows []domain.Transaction,
	first, last bool, grandTotal domain.Rupiah, totalCount int,
	pageNumber, pageCount int, generatedAt time.Time) string {

	var b strings.Builder
	text := func(x, y int, font string, size int, value string) {
		fmt.Fprintf(&b, "BT /%s %d Tf %d %d Td (%s) Tj ET\n",
			font, size, x, y, escape(value))
	}
	textRight := func(xEnd, y int, font string, size int, value string) {
		// Lebar rata-rata Helvetica ~0,52 * ukuran font per karakter;
		// cukup akurat untuk rata kanan angka rupiah.
		width := int(float64(len([]rune(value))) * float64(size) * 0.52)
		text(xEnd-width, y, font, size, value)
	}
	line := func(y int) {
		fmt.Fprintf(&b, "0.7 g %d %d m %d %d l S 0 g\n", margin, y, pageWidth-margin, y)
	}

	y := pageHeight - margin
	if first {
		text(margin, y, "F2", 18, "Laporan Pengeluaran Bulanan")
		y -= 24
		text(margin, y, "F1", 12, workspaceName)
		y -= 18
		text(margin, y, "F1", 11, "Periode: "+PeriodLabel(month))
		y -= 16
		text(margin, y, "F1", 10, "Dibuat pada: "+dateLabel(generatedAt))
		y -= 26
	} else {
		text(margin, y, "F2", 13,
			"Laporan Pengeluaran Bulanan — "+PeriodLabel(month)+" (lanjutan)")
		y -= 28
	}

	// Header tabel.
	text(colDate, y, "F2", 10, "Tanggal")
	text(colMerchant, y, "F2", 10, "Merchant")
	text(colCategory, y, "F2", 10, "Kategori")
	textRight(colTotalEnd, y, "F2", 10, "Total")
	y -= 6
	line(y)
	y -= rowHeight

	if len(rows) == 0 {
		text(margin, y, "F1", 11,
			"Tidak ada transaksi yang disetujui pada periode ini.")
		y -= rowHeight
	}
	for _, tx := range rows {
		label := categoryLabels[tx.Category]
		if label == "" {
			label = string(tx.Category)
		}
		text(colDate, y, "F1", 10, tx.Date)
		text(colMerchant, y, "F1", 10, truncate(tx.Merchant, 40))
		text(colCategory, y, "F1", 10, truncate(label, 24))
		textRight(colTotalEnd, y, "F1", 10, FormatRupiah(tx.Total))
		y -= rowHeight
	}

	if last {
		y -= 2
		line(y)
		y -= rowHeight + 4
		text(colMerchant, y, "F2", 11,
			fmt.Sprintf("Total keseluruhan (%d transaksi)", totalCount))
		textRight(colTotalEnd, y, "F2", 11, FormatRupiah(grandTotal))
	}

	textRight(colTotalEnd, margin-16, "F1", 9,
		fmt.Sprintf("Halaman %d dari %d", pageNumber, pageCount))
	return b.String()
}

func truncate(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes-3]) + "..."
}

// escape menyiapkan string untuk literal PDF ( ... ) dengan encoding
// WinAnsi: karakter khusus di-escape, Latin-1 ditulis oktal, sisanya
// diganti tanda hubung/tanya supaya tidak merusak struktur berkas.
func escape(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r <= 0x7e:
			b.WriteRune(r)
		case r == '—' || r == '–':
			b.WriteByte('-')
		case r >= 0xa0 && r <= 0xff:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// assemble menyusun objek PDF + tabel xref dengan offset byte persis.
// Urutan objek: 1 katalog, 2 pages, 3 font reguler, 4 font tebal,
// lalu pasangan (page, content) per halaman.
func assemble(contents []string) []byte {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"", // pages, diisi setelah nomor objek halaman diketahui
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
	}
	kids := make([]string, len(contents))
	for i, content := range contents {
		pageObject := 5 + i*2
		contentObject := pageObject + 1
		kids[i] = fmt.Sprintf("%d 0 R", pageObject)
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] "+
				"/Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
				pageWidth, pageHeight, contentObject),
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
		)
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(contents))

	var out strings.Builder
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, object := range objects {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xrefStart := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(objects)+1)
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%EOF\n",
		len(objects)+1, xrefStart)
	return []byte(out.String())
}
