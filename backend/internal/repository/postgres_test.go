package repository

import (
	"context"
	"os"
	"strings"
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

	// --- Phase 2: undangan, antrean ekstraksi, receipt ---
	invitee, err := repo.CreateUser(ctx, domain.User{
		ID: "11111111-2222-4333-8444-555555555556", Name: "Undangan Integrasi",
		Email: "undangan@strukku.test", PasswordHash: "hash-uji",
	})
	if err != nil && err != ErrConflict {
		t.Fatalf("create invitee: %v", err)
	}
	if err == ErrConflict {
		invitee, err = repo.GetUserByEmail(ctx, "undangan@strukku.test")
		if err != nil {
			t.Fatalf("get invitee: %v", err)
		}
	}
	// Bersihkan sisa run sebelumnya supaya test bisa diulang.
	_, _ = repo.pool.Exec(ctx, `DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, ws.ID, invitee.ID)
	_, _ = repo.pool.Exec(ctx, `DELETE FROM workspace_invites WHERE id = '11111111-2222-4333-8444-555555555557'`)
	_, _ = repo.pool.Exec(ctx, `DELETE FROM extraction_jobs WHERE id = '11111111-2222-4333-8444-555555555558'`)

	now := time.Now()
	invite, err := repo.CreateInvite(ctx, domain.Invite{
		ID: "11111111-2222-4333-8444-555555555557", WorkspaceID: ws.ID,
		Email: invitee.Email, Role: domain.RoleStaff, TokenHash: "hash-integrasi",
		ExpiresAt: now.Add(24 * time.Hour), CreatedBy: user.ID, CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	pending, err := repo.ListPendingInvites(ctx, ws.ID, now)
	if err != nil || len(pending) != 1 || pending[0].ID != invite.ID {
		t.Fatalf("list pending = %+v, %v", pending, err)
	}
	if _, err := repo.AcceptInvite(ctx, "hash-integrasi", invitee.ID, now); err != nil {
		t.Fatalf("accept invite: %v", err)
	}
	if role, err := repo.GetMembership(ctx, ws.ID, invitee.ID); err != nil || role != domain.RoleStaff {
		t.Errorf("membership invitee = %q, %v; mau staff", role, err)
	}
	// Sekali pakai: penerimaan kedua konflik.
	if _, err := repo.AcceptInvite(ctx, "hash-integrasi", invitee.ID, now); err != ErrConflict {
		t.Errorf("accept ulang = %v, mau ErrConflict", err)
	}

	job, err := repo.CreateJob(ctx, domain.ExtractionJob{
		ID: "11111111-2222-4333-8444-555555555558", WorkspaceID: ws.ID,
		CreatedBy: user.ID, Status: domain.JobQueued,
		StorageKey: "extractions/" + ws.ID + "/job.png", ContentType: "image/png",
		SizeBytes: 123, OriginalName: "struk.png", CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	claimed, found, err := repo.ClaimNextJob(ctx, now)
	if err != nil || !found || claimed.ID != job.ID ||
		claimed.Status != domain.JobProcessing || claimed.Attempts != 1 {
		t.Fatalf("claim = %+v, %v, %v", claimed, found, err)
	}
	if err := repo.FailJob(ctx, job.ID, "gagal uji", now); err != nil {
		t.Fatalf("fail job: %v", err)
	}
	retried, err := repo.RetryJob(ctx, ws.ID, job.ID, 3, now)
	if err != nil || retried.Status != domain.JobQueued {
		t.Fatalf("retry job = %+v, %v", retried, err)
	}
	if _, found, err := repo.ClaimNextJob(ctx, now); err != nil || !found {
		t.Fatalf("claim ulang = %v, %v", found, err)
	}
	if err := repo.CompleteJob(ctx, job.ID, []byte(`{"mode":"contoh"}`), now); err != nil {
		t.Fatalf("complete job: %v", err)
	}
	done, err := repo.GetJob(ctx, ws.ID, job.ID)
	if err != nil || done.Status != domain.JobDone || done.Attempts != 2 ||
		!strings.Contains(string(done.Result), "contoh") {
		t.Errorf("job done = %+v, %v", done, err)
	}
	if _, err := repo.GetJob(ctx, "11111111-2222-4333-8444-555555555599", job.ID); err != ErrNotFound {
		t.Errorf("get job workspace lain = %v, mau ErrNotFound", err)
	}

	// Transaksi dengan receipt + extraction_job_id.
	tx2 := tx
	tx2.ID = "11111111-2222-4333-8444-555555555559"
	tx2.ReceiptKey = "receipts/" + ws.ID + "/" + tx2.ID + ".png"
	tx2.ReceiptContentType = "image/png"
	tx2.ReceiptSize = 123
	tx2.ExtractionJobID = job.ID
	_ = repo.DeleteTransaction(ctx, ws.ID, tx2.ID)
	if _, err := repo.CreateTransaction(ctx, tx2); err != nil {
		t.Fatalf("create tx receipt: %v", err)
	}
	fetched2, err := repo.GetTransaction(ctx, ws.ID, tx2.ID)
	if err != nil || !fetched2.HasReceipt() || fetched2.ReceiptSize != 123 ||
		fetched2.ExtractionJobID != job.ID {
		t.Errorf("tx receipt terbaca = %+v, %v", fetched2, err)
	}
	if err := repo.DeleteTransaction(ctx, ws.ID, tx2.ID); err != nil {
		t.Fatalf("delete tx receipt: %v", err)
	}
}
