package extractor

import (
	"context"
	"hash/fnv"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Sample mengembalikan struk contoh realistis konteks UMKM Indonesia.
// Dipakai saat GEMINI_API_KEY kosong supaya seluruh alur aplikasi
// (upload -> edit -> simpan -> dashboard) tetap bisa dicoba penuh
// tanpa kunci dan tanpa biaya. UI menampilkan badge mode contoh
// secara jujur.
type Sample struct{}

func NewSample() Sample { return Sample{} }

func (Sample) Mode() Mode { return ModeContoh }

func daysAgo(days int) string {
	return time.Now().AddDate(0, 0, -days).Format("2006-01-02")
}

func samples() []domain.Extraction {
	return []domain.Extraction{
		{
			Merchant: "Toko Bahan Kue Sinar Jaya",
			Date:     daysAgo(1),
			Items: []domain.Item{
				{Name: "Tepung terigu protein sedang 1kg", Qty: 10, UnitPrice: 12500},
				{Name: "Gula pasir 1kg", Qty: 5, UnitPrice: 17500},
				{Name: "Mentega 200g", Qty: 8, UnitPrice: 22000},
				{Name: "Telur ayam 1 tray", Qty: 2, UnitPrice: 58000},
			},
			Subtotal: 504500, Tax: 0, Discount: 4500, Total: 500000,
			PaymentMethod: "Transfer bank", Category: domain.CategoryBahanBaku,
		},
		{
			Merchant:      "SPBU Pertamina 34.171.02",
			Date:          daysAgo(2),
			Items:         []domain.Item{{Name: "Pertalite", Qty: 15, UnitPrice: 10000}},
			Subtotal:      150000,
			Total:         150000,
			PaymentMethod: "Tunai", Category: domain.CategoryTransport,
		},
		{
			Merchant: "Toko Plastik & Kemasan Berkah",
			Date:     daysAgo(3),
			Items: []domain.Item{
				{Name: "Box makanan 750ml (isi 50)", Qty: 4, UnitPrice: 42000},
				{Name: "Kantong plastik HD 25x40 (1 pak)", Qty: 3, UnitPrice: 28000},
				{Name: "Label stiker logo (1 roll)", Qty: 1, UnitPrice: 65000},
			},
			Subtotal: 317000, Tax: 0, Discount: 7000, Total: 310000,
			PaymentMethod: "QRIS", Category: domain.CategoryKemasan,
		},
	}
}

func (Sample) Extract(_ context.Context, file File) (domain.Extraction, error) {
	// Pilihan contoh deterministik dari nama+ukuran file,
	// supaya file yang sama memberi hasil yang sama.
	h := fnv.New32a()
	_, _ = h.Write([]byte(file.Name))
	all := samples()
	return all[int(h.Sum32()+uint32(len(file.Bytes)))%len(all)], nil
}
