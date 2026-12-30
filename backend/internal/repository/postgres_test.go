package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Test integrasi PostgreSQL asli. Di-skip bila TEST_DATABASE_URL kosong,
// supaya go test tetap hijau di mesin tanpa database.
func TestPostgresIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL kosong; melewati uji integrasi PostgreSQL")
	}
	ctx := context.Background()
	repo, err := NewPostgres(ctx, url)
	if err != nil {
		t.Fatalf("koneksi: %v", err)
	}
	defer repo.Close()
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	// Migrasi kedua harus idempoten.
	if err := repo.Migrate(ctx); err != nil {
		t.Fatalf("migrasi ulang: %v", err)
	}

	user, err := repo.CreateUser(ctx, domain.User{
		ID: "11111111-2222-4333-8444-555555555551", Name: "Uji Integrasi",
		Email: "integrasi@strukku.test", PasswordHash: "hash-uji",
	})
	if err != nil && err != ErrConflict {
		t.Fatalf("create user: %v", err)
	}
	if err == ErrConflict {
		user, err = repo.GetUserByEmail(ctx, "integrasi@strukku.test")
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
	}
	ws, err := repo.CreateWorkspace(ctx, domain.Workspace{
		ID: "11111111-2222-4333-8444-555555555552", Name: "Workspace Integrasi",
	}, user.ID)
	if err != nil && err != ErrConflict {
		t.Fatalf("create workspace: %v", err)
	}
	if err == ErrConflict {
		ws, err = repo.GetWorkspace(ctx, "11111111-2222-4333-8444-555555555552")
		if err != nil {
			t.Fatalf("get workspace: %v", err)
		}
	}
	role, err := repo.GetMembership(ctx, ws.ID, user.ID)
	if err != nil || role != domain.RoleOwner {
		t.Fatalf("membership owner: role=%q err=%v", role, err)
	}

	tx := domain.Transaction{
		ID: "11111111-2222-4333-8444-555555555555",
		Extraction: domain.Extraction{
			Merchant: "Toko Integrasi", Date: "2026-12-10",
			Items:    []domain.Item{{Name: "Kopi 200g", Qty: 2, UnitPrice: 45000}},
			Subtotal: 90000, Total: 90000,
			PaymentMethod: "QRIS", Category: domain.CategoryBahanBaku,
		},
		Source: "manual", WorkspaceID: ws.ID, CreatedBy: user.ID,
		Status: domain.StatusApproved, CreatedAt: time.Now(),
	}
	_ = repo.DeleteTransaction(ctx, ws.ID, tx.ID)
	created, err := repo.CreateTransaction(ctx, tx)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.CreatedAt.IsZero() {
		t.Error("created_at harus terisi dari database")
	}
	fetched, err := repo.GetTransaction(ctx, ws.ID, tx.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(fetched.Items) != 1 || fetched.Items[0].Name != "Kopi 200g" || fetched.Total != 90000 {
		t.Errorf("data terbaca tidak sesuai: %+v", fetched)
	}
	// Isolasi: workspace lain tidak boleh melihat transaksi ini.
	if _, err := repo.GetTransaction(ctx, "11111111-2222-4333-8444-555555555599", tx.ID); err != ErrNotFound {
		t.Errorf("get dari workspace lain harus ErrNotFound, dapat %v", err)
	}
	if err := repo.DeleteTransaction(ctx, ws.ID, tx.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.GetTransaction(ctx, ws.ID, tx.ID); err != ErrNotFound {
		t.Errorf("get setelah hapus harus ErrNotFound, dapat %v", err)
	}
}
