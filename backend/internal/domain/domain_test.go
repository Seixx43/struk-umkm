package domain

import (
	"testing"
	"time"
)

func validExtraction() Extraction {
	return Extraction{
		Merchant: "Toko Bahan Kue Sinar Jaya",
		Date:     "2026-12-10",
		Items: []Item{
			{Name: "Tepung 1kg", Qty: 10, UnitPrice: 12500},
			{Name: "Gula 1kg", Qty: 5, UnitPrice: 17500},
		},
		Subtotal: 212500, Tax: 0, Discount: 2500, Total: 210000,
		PaymentMethod: "QRIS", Category: CategoryBahanBaku,
	}
}

func TestItemsTotalAndExpectedTotal(t *testing.T) {
	e := validExtraction()
	if got := e.ItemsTotal(); got != 212500 {
		t.Errorf("ItemsTotal = %d, mau 212500", got)
	}
	if got := e.ExpectedTotal(); got != 210000 {
		t.Errorf("ExpectedTotal = %d, mau 210000", got)
	}
}

func TestWarningsCleanReceipt(t *testing.T) {
	e := validExtraction()
	if warnings := e.Warnings(time.Date(2026, 12, 13, 0, 0, 0, 0, time.Local)); len(warnings) != 0 {
		t.Errorf("struk bersih tidak boleh ada peringatan, dapat %v", warnings)
	}
}

func TestWarningsMismatchAndFutureDate(t *testing.T) {
	e := validExtraction()
	e.Total = 999999
	e.Date = "2030-01-01"
	warnings := e.Warnings(time.Date(2026, 12, 13, 0, 0, 0, 0, time.Local))
	if len(warnings) < 2 {
		t.Errorf("mau minimal 2 peringatan (selisih total + tanggal masa depan), dapat %v", warnings)
	}
}

func TestValidateRejectsBadPayloads(t *testing.T) {
	cases := map[string]func(*Extraction){
		"merchant kosong": func(e *Extraction) { e.Merchant = " " },
		"tanggal invalid": func(e *Extraction) { e.Date = "10-12-2026" },
		"tanpa item":      func(e *Extraction) { e.Items = nil },
		"qty nol":         func(e *Extraction) { e.Items[0].Qty = 0 },
		"harga negatif":   func(e *Extraction) { e.Items[0].UnitPrice = -1 },
		"total nol":       func(e *Extraction) { e.Total = 0 },
		"kategori asing":  func(e *Extraction) { e.Category = "elektronik" },
		"pajak negatif":   func(e *Extraction) { e.Tax = -100 },
	}
	for name, mutate := range cases {
		e := validExtraction()
		mutate(&e)
		if err := e.Validate(); err == nil {
			t.Errorf("%s: Validate harus gagal", name)
		}
	}
}

func TestValidateDefaultsPaymentMethod(t *testing.T) {
	e := validExtraction()
	e.PaymentMethod = ""
	if err := e.Validate(); err != nil {
		t.Fatalf("Validate gagal: %v", err)
	}
	if e.PaymentMethod != "Tunai" {
		t.Errorf("PaymentMethod = %q, mau Tunai", e.PaymentMethod)
	}
}
