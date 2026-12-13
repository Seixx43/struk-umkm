package service

import (
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Tanggal seed relatif terhadap hari ini (bulan berjalan dan bulan lalu)
// supaya statistik "bulan ini" selalu terisi saat pertama dibuka.
func seedDate(monthOffset, day int) string {
	now := time.Now()
	// Hari dibatasi 1-28 agar valid di semua bulan.
	if day > 28 {
		day = 28
	}
	date := time.Date(now.Year(), now.Month()+time.Month(monthOffset), day, 0, 0, 0, 0, time.Local)
	if date.After(now) {
		date = now
	}
	return date.Format("2006-01-02")
}

func seedExtractions() []domain.Extraction {
	return []domain.Extraction{
		{
			Merchant: "Toko Bahan Kue Sinar Jaya", Date: seedDate(0, 2),
			Items: []domain.Item{
				{Name: "Tepung terigu protein sedang 1kg", Qty: 10, UnitPrice: 12500},
				{Name: "Gula pasir 1kg", Qty: 5, UnitPrice: 17500},
				{Name: "Mentega 200g", Qty: 8, UnitPrice: 22000},
				{Name: "Telur ayam 1 tray", Qty: 2, UnitPrice: 58000},
			},
			Subtotal: 504500, Discount: 4500, Total: 500000,
			PaymentMethod: "Transfer bank", Category: domain.CategoryBahanBaku,
		},
		{
			Merchant: "Pasar Induk Kramat Jati", Date: seedDate(0, 4),
			Items: []domain.Item{
				{Name: "Cabai rawit merah 1kg", Qty: 3, UnitPrice: 45000},
				{Name: "Bawang merah 1kg", Qty: 5, UnitPrice: 38000},
				{Name: "Minyak goreng 2L", Qty: 4, UnitPrice: 42000},
			},
			Subtotal: 493000, Total: 493000,
			PaymentMethod: "Tunai", Category: domain.CategoryBahanBaku,
		},
		{
			Merchant: "SPBU Pertamina 34.171.02", Date: seedDate(0, 5),
			Items:    []domain.Item{{Name: "Pertalite", Qty: 15, UnitPrice: 10000}},
			Subtotal: 150000, Total: 150000,
			PaymentMethod: "Tunai", Category: domain.CategoryTransport,
		},
		{
			Merchant: "PLN Token Listrik", Date: seedDate(0, 6),
			Items:    []domain.Item{{Name: "Token listrik prabayar", Qty: 1, UnitPrice: 200000}},
			Subtotal: 200000, Total: 200000,
			PaymentMethod: "E-wallet", Category: domain.CategoryListrikAir,
		},
		{
			Merchant: "Toko Plastik & Kemasan Berkah", Date: seedDate(0, 8),
			Items: []domain.Item{
				{Name: "Box makanan 750ml (isi 50)", Qty: 4, UnitPrice: 42000},
				{Name: "Kantong plastik HD 25x40 (1 pak)", Qty: 3, UnitPrice: 28000},
				{Name: "Label stiker logo (1 roll)", Qty: 1, UnitPrice: 65000},
			},
			Subtotal: 317000, Discount: 7000, Total: 310000,
			PaymentMethod: "QRIS", Category: domain.CategoryKemasan,
		},
		{
			Merchant: "J&T Express", Date: seedDate(0, 9),
			Items:    []domain.Item{{Name: "Ongkir paket reguler", Qty: 12, UnitPrice: 9000}},
			Subtotal: 108000, Total: 108000,
			PaymentMethod: "E-wallet", Category: domain.CategoryTransport,
		},
		{
			Merchant: "Meta Ads", Date: seedDate(0, 10),
			Items:    []domain.Item{{Name: "Iklan Instagram 7 hari", Qty: 1, UnitPrice: 150000}},
			Subtotal: 150000, Tax: 16500, Total: 166500,
			PaymentMethod: "Kartu debit", Category: domain.CategoryPemasaran,
		},
		{
			Merchant: "Toko Bahan Kue Sinar Jaya", Date: seedDate(-1, 12),
			Items: []domain.Item{
				{Name: "Cokelat bubuk 500g", Qty: 6, UnitPrice: 68000},
				{Name: "Susu UHT 1L", Qty: 12, UnitPrice: 19500},
			},
			Subtotal: 642000, Total: 642000,
			PaymentMethod: "Transfer bank", Category: domain.CategoryBahanBaku,
		},
		{
			Merchant: "Sewa Kios Pasar Modern", Date: seedDate(-1, 1),
			Items:    []domain.Item{{Name: "Sewa kios bulanan", Qty: 1, UnitPrice: 1500000}},
			Subtotal: 1500000, Total: 1500000,
			PaymentMethod: "Transfer bank", Category: domain.CategorySewa,
		},
		{
			Merchant: "Toko Peralatan Dapur Makmur", Date: seedDate(-1, 15),
			Items: []domain.Item{
				{Name: "Loyang aluminium 20cm", Qty: 6, UnitPrice: 35000},
				{Name: "Spatula silikon", Qty: 4, UnitPrice: 25000},
			},
			Subtotal: 310000, Discount: 10000, Total: 300000,
			PaymentMethod: "QRIS", Category: domain.CategoryPeralatan,
		},
	}
}
