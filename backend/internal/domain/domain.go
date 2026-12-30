// Package domain berisi model inti StrukKu: struk, item, transaksi,
// kategori, dan aturan validasi. Uang selalu integer rupiah (int64),
// tidak pernah float, supaya buku kas tidak kena galat pembulatan.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Rupiah adalah nominal uang dalam rupiah bulat.
type Rupiah = int64

type Category string

const (
	CategoryBahanBaku   Category = "bahan-baku"
	CategoryKemasan     Category = "kemasan"
	CategoryTransport   Category = "transport"
	CategoryListrikAir  Category = "listrik-air"
	CategorySewa        Category = "sewa"
	CategoryGaji        Category = "gaji"
	CategoryPemasaran   Category = "pemasaran"
	CategoryPeralatan   Category = "peralatan"
	CategoryOperasional Category = "operasional"
	CategoryLainnya     Category = "lainnya"
)

var Categories = []Category{
	CategoryBahanBaku, CategoryKemasan, CategoryTransport, CategoryListrikAir,
	CategorySewa, CategoryGaji, CategoryPemasaran, CategoryPeralatan,
	CategoryOperasional, CategoryLainnya,
}

func (c Category) Valid() bool {
	for _, known := range Categories {
		if c == known {
			return true
		}
	}
	return false
}

type Item struct {
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	UnitPrice Rupiah `json:"unitPrice"`
}

func (i Item) Subtotal() Rupiah { return Rupiah(i.Qty) * i.UnitPrice }

// Extraction adalah hasil ekstraksi satu struk, sebelum dikonfirmasi user.
type Extraction struct {
	Merchant      string   `json:"merchant"`
	Date          string   `json:"date"` // YYYY-MM-DD
	Items         []Item   `json:"items"`
	Subtotal      Rupiah   `json:"subtotal"`
	Tax           Rupiah   `json:"tax"`
	Discount      Rupiah   `json:"discount"`
	Total         Rupiah   `json:"total"`
	PaymentMethod string   `json:"paymentMethod"`
	Category      Category `json:"category"`
}

func (e Extraction) ItemsTotal() Rupiah {
	var sum Rupiah
	for _, item := range e.Items {
		sum += item.Subtotal()
	}
	return sum
}

// ExpectedTotal adalah total menurut hitungan kita: item + pajak - diskon.
func (e Extraction) ExpectedTotal() Rupiah {
	return e.ItemsTotal() + e.Tax - e.Discount
}

// Warnings memeriksa kewajaran hasil ekstraksi. Bukan galat fatal:
// struk asli kadang membulatkan, AI/OCR kadang salah baca satu angka,
// jadi user yang memutuskan setelah melihat peringatan di form edit.
func (e Extraction) Warnings(today time.Time) []string {
	warnings := []string{}
	if e.Total <= 0 {
		warnings = append(warnings, "Total terbaca Rp0 atau negatif — periksa kembali angka total di struk.")
	}
	// Toleransi pembulatan: Rp100 atau 1% dari total, mana yang lebih besar.
	tolerance := e.Total / 100
	if tolerance < 100 {
		tolerance = 100
	}
	if diff := abs(e.ExpectedTotal() - e.Total); diff > tolerance {
		warnings = append(warnings, fmt.Sprintf(
			"Jumlah item + pajak - diskon tidak sama dengan total struk (selisih %d rupiah). Periksa item yang mungkin terlewat atau salah baca.", diff))
	}
	if e.Subtotal > 0 {
		if diff := abs(e.ItemsTotal() - e.Subtotal); diff > tolerance {
			warnings = append(warnings, "Subtotal struk tidak sama dengan jumlah subtotal item.")
		}
	}
	parsed, err := time.Parse("2006-01-02", e.Date)
	if err != nil {
		warnings = append(warnings, "Tanggal tidak terbaca dalam format yang valid.")
	} else {
		startOfToday := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
		if parsed.After(startOfToday.Add(24 * time.Hour)) {
			warnings = append(warnings, "Tanggal struk berada di masa depan — mungkin salah baca tahun.")
		} else if parsed.Before(startOfToday.AddDate(-5, 0, 0)) {
			warnings = append(warnings, "Tanggal struk lebih dari 5 tahun lalu — mungkin salah baca tahun.")
		}
	}
	if len(e.Items) == 0 {
		warnings = append(warnings, "Tidak ada item yang terbaca dari struk ini.")
	}
	return warnings
}

func abs(v Rupiah) Rupiah {
	if v < 0 {
		return -v
	}
	return v
}

// Transaction adalah ekstraksi yang sudah dikonfirmasi dan tersimpan.
type Transaction struct {
	ID string `json:"id"`
	Extraction
	// Source: "ai" (Gemini), "contoh" (mode contoh), atau "manual".
	Source      string     `json:"source"`
	WorkspaceID string     `json:"workspaceId"`
	CreatedBy   string     `json:"createdBy,omitempty"`
	Status      TxStatus   `json:"status"`
	ReviewedBy  string     `json:"reviewedBy,omitempty"`
	ReviewedAt  *time.Time `json:"reviewedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (t Transaction) Month() string {
	if len(t.Date) >= 7 {
		return t.Date[:7]
	}
	return ""
}

var ErrValidation = errors.New("validasi gagal")

// Validate memeriksa payload transaksi secara ketat sebelum masuk
// penyimpanan: field wajib, tanggal valid, uang non-negatif, kategori dikenal.
func (e *Extraction) Validate() error {
	e.Merchant = strings.TrimSpace(e.Merchant)
	if e.Merchant == "" {
		return fmt.Errorf("%w: merchant wajib diisi", ErrValidation)
	}
	if _, err := time.Parse("2006-01-02", e.Date); err != nil {
		return fmt.Errorf("%w: date harus tanggal valid berformat YYYY-MM-DD", ErrValidation)
	}
	if len(e.Items) == 0 {
		return fmt.Errorf("%w: items harus berisi minimal satu item", ErrValidation)
	}
	for i := range e.Items {
		e.Items[i].Name = strings.TrimSpace(e.Items[i].Name)
		if e.Items[i].Name == "" {
			return fmt.Errorf("%w: nama item ke-%d wajib diisi", ErrValidation, i+1)
		}
		if e.Items[i].Qty <= 0 {
			return fmt.Errorf("%w: qty item %q harus > 0", ErrValidation, e.Items[i].Name)
		}
		if e.Items[i].UnitPrice < 0 {
			return fmt.Errorf("%w: harga satuan item %q tidak boleh negatif", ErrValidation, e.Items[i].Name)
		}
	}
	for field, value := range map[string]Rupiah{
		"subtotal": e.Subtotal, "tax": e.Tax, "discount": e.Discount, "total": e.Total,
	} {
		if value < 0 {
			return fmt.Errorf("%w: %s tidak boleh negatif", ErrValidation, field)
		}
	}
	if e.Total <= 0 {
		return fmt.Errorf("%w: total transaksi harus lebih dari Rp0", ErrValidation)
	}
	if !e.Category.Valid() {
		return fmt.Errorf("%w: category tidak dikenal", ErrValidation)
	}
	e.PaymentMethod = strings.TrimSpace(e.PaymentMethod)
	if e.PaymentMethod == "" {
		e.PaymentMethod = "Tunai"
	}
	return nil
}

// --- Multi-tenant SaaS (Phase 1) ---

type Role string

const (
	RoleOwner Role = "owner"
	RoleAdmin Role = "admin"
	RoleStaff Role = "staff"
)

func (r Role) Valid() bool { return r == RoleOwner || r == RoleAdmin || r == RoleStaff }

// CanReview: owner/admin boleh approve/reject dan mengelola budget/audit.
func (r Role) CanReview() bool { return r == RoleOwner || r == RoleAdmin }

type TxStatus string

const (
	StatusPending  TxStatus = "pending"
	StatusApproved TxStatus = "approved"
	StatusRejected TxStatus = "rejected"
)

func (s TxStatus) Valid() bool {
	return s == StatusPending || s == StatusApproved || s == StatusRejected
}

// User tidak pernah membawa password hash ke JSON.
type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
}

type Workspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// WorkspaceMembership adalah workspace beserta peran user yang meminta.
type WorkspaceMembership struct {
	Workspace
	Role Role `json:"role"`
}

type Member struct {
	UserID    string    `json:"userId"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      Role      `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type AuditLog struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	ActorID     string    `json:"actorId,omitempty"`
	ActorName   string    `json:"actorName,omitempty"`
	Action      string    `json:"action"`
	EntityType  string    `json:"entityType"`
	EntityID    string    `json:"entityId,omitempty"`
	Detail      string    `json:"detail,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Budget adalah batas pengeluaran satu kategori untuk satu periode YYYY-MM.
type Budget struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Category    Category  `json:"category"`
	Period      string    `json:"period"`
	LimitAmount Rupiah    `json:"limitAmount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
