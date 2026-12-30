package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/internal/repository"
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

// --- Seed demo (SEED_DEMO=true) ---
//
// Akun demo publik yang disengaja untuk portofolio:
// demo@strukku.id / demo12345. Hanya dibuat bila SEED_DEMO=true,
// tidak pernah otomatis di produksi. Idempoten: ID tetap, dan
// transaksi contoh hanya ditambah bila workspace demo masih kosong.

const (
	DemoEmail       = "demo@strukku.id"
	DemoPassword    = "demo12345"
	demoUserID      = "10000000-0000-4000-8000-000000000001"
	demoWorkspaceID = "10000000-0000-4000-8000-000000000002"
	demoBudgetID    = "10000000-0000-4000-8000-000000000003"
)

func (s *Service) SeedDemo(ctx context.Context) error {
	user, err := s.repo.GetUserByEmail(ctx, DemoEmail)
	if errors.Is(err, repository.ErrNotFound) {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(DemoPassword), bcrypt.DefaultCost)
		if hashErr != nil {
			return hashErr
		}
		user, err = s.repo.CreateUser(ctx, domain.User{
			ID: demoUserID, Name: "Demo StrukKu", Email: DemoEmail,
			PasswordHash: string(hash),
		})
		if errors.Is(err, repository.ErrConflict) {
			user, err = s.repo.GetUserByEmail(ctx, DemoEmail)
		}
	}
	if err != nil {
		return fmt.Errorf("seed user demo: %w", err)
	}

	if _, err := s.repo.GetWorkspace(ctx, demoWorkspaceID); errors.Is(err, repository.ErrNotFound) {
		if _, err := s.repo.CreateWorkspace(ctx, domain.Workspace{
			ID: demoWorkspaceID, Name: "Dapur Contoh (Demo)",
		}, user.ID); err != nil && !errors.Is(err, repository.ErrConflict) {
			return fmt.Errorf("seed workspace demo: %w", err)
		}
	} else if err != nil {
		return err
	}
	// Pastikan user demo owner workspace demo (mis. workspace sudah ada
	// dari run sebelumnya tapi membership terhapus manual).
	if _, err := s.repo.GetMembership(ctx, demoWorkspaceID, user.ID); errors.Is(err, repository.ErrNotFound) {
		if err := s.repo.AddMember(ctx, demoWorkspaceID, user.ID, domain.RoleOwner); err != nil &&
			!errors.Is(err, repository.ErrConflict) {
			return err
		}
	}

	existing, err := s.repo.ListTransactions(ctx, demoWorkspaceID, repository.Filter{})
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		now := time.Now()
		for i, extraction := range seedExtractions() {
			status := domain.StatusApproved
			// Dua transaksi bulan berjalan dibiarkan pending supaya
			// antrean approval langsung terlihat di demo.
			if i == 1 || i == 4 {
				status = domain.StatusPending
			}
			tx := domain.Transaction{
				ID:          fmt.Sprintf("10000000-0000-4000-8000-%012d", 100+i),
				Extraction:  extraction,
				Source:      "contoh",
				WorkspaceID: demoWorkspaceID,
				CreatedBy:   user.ID,
				Status:      status,
				CreatedAt:   now,
			}
			if status == domain.StatusApproved {
				tx.ReviewedBy = user.ID
				tx.ReviewedAt = &now
			}
			if _, err := s.repo.CreateTransaction(ctx, tx); err != nil &&
				!errors.Is(err, repository.ErrConflict) {
				return fmt.Errorf("seed transaksi demo: %w", err)
			}
		}
	}

	period := time.Now().Format("2006-01")
	budgets, err := s.repo.ListBudgets(ctx, demoWorkspaceID, period)
	if err != nil {
		return err
	}
	if len(budgets) == 0 {
		if _, err := s.repo.CreateBudget(ctx, domain.Budget{
			ID: demoBudgetID, WorkspaceID: demoWorkspaceID,
			Category: domain.CategoryBahanBaku, Period: period, LimitAmount: 1500000,
		}); err != nil && !errors.Is(err, repository.ErrConflict) {
			return fmt.Errorf("seed budget demo: %w", err)
		}
	}
	return nil
}
