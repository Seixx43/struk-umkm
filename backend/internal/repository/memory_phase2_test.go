package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

func seedMemoryUserWorkspace(t *testing.T, repo *Memory) (domain.User, domain.Workspace) {
	t.Helper()
	ctx := context.Background()
	user, err := repo.CreateUser(ctx, domain.User{
		ID: "user-owner", Name: "Owner", Email: "owner@uji.id", PasswordHash: "hash",
	})
	if err != nil {
		t.Fatal(err)
	}
	ws, err := repo.CreateWorkspace(ctx, domain.Workspace{ID: "ws-1", Name: "Bisnis"}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return user, ws
}

// Dua klaim bersamaan atas satu job queued: tepat satu yang menang,
// job tidak pernah diproses dua kali.
func TestMemoryClaimNextJobConcurrent(t *testing.T) {
	ctx := context.Background()
	repo := NewMemory()
	owner, ws := seedMemoryUserWorkspace(t, repo)
	if _, err := repo.CreateJob(ctx, domain.ExtractionJob{
		ID: "job-1", WorkspaceID: ws.ID, CreatedBy: owner.ID,
		Status: domain.JobQueued, StorageKey: "extractions/ws-1/job-1.png",
		ContentType: "image/png", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, found, err := repo.ClaimNextJob(ctx, time.Now())
			if err != nil {
				t.Error(err)
			}
			results <- found
		}()
	}
	wg.Wait()
	close(results)
	claimed := 0
	for found := range results {
		if found {
			claimed++
		}
	}
	if claimed != 1 {
		t.Errorf("klaim menang = %d, mau tepat 1", claimed)
	}
	job, err := repo.GetJob(ctx, ws.ID, "job-1")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != domain.JobProcessing || job.Attempts != 1 {
		t.Errorf("job setelah klaim = %+v, mau processing attempts 1", job)
	}
	// Klaim berikutnya: antrean kosong.
	if _, found, err := repo.ClaimNextJob(ctx, time.Now()); err != nil || found {
		t.Errorf("klaim kedua = found %v err %v, mau kosong", found, err)
	}
}

// Penerimaan undangan bersamaan: tepat satu sukses (sekali pakai).
func TestMemoryAcceptInviteConcurrent(t *testing.T) {
	ctx := context.Background()
	repo := NewMemory()
	owner, ws := seedMemoryUserWorkspace(t, repo)
	invitee, err := repo.CreateUser(ctx, domain.User{
		ID: "user-invitee", Name: "Tamu", Email: "tamu@uji.id", PasswordHash: "hash",
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := repo.CreateInvite(ctx, domain.Invite{
		ID: "invite-1", WorkspaceID: ws.ID, Email: invitee.Email,
		Role: domain.RoleStaff, TokenHash: "hash-token",
		ExpiresAt: now.Add(24 * time.Hour), CreatedBy: owner.ID, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	const attempts = 8
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.AcceptInvite(ctx, "hash-token", invitee.ID, time.Now())
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	succeeded, conflicts := 0, 0
	for err := range results {
		switch err {
		case nil:
			succeeded++
		case ErrConflict:
			conflicts++
		default:
			t.Errorf("galat tak terduga: %v", err)
		}
	}
	if succeeded != 1 || conflicts != attempts-1 {
		t.Errorf("sukses %d konflik %d, mau 1 dan %d", succeeded, conflicts, attempts-1)
	}
	role, err := repo.GetMembership(ctx, ws.ID, invitee.ID)
	if err != nil || role != domain.RoleStaff {
		t.Errorf("membership invitee = %q %v, mau staff", role, err)
	}
}

// Sudah member: AcceptInvite konflik dan undangan tidak terkonsumsi.
func TestMemoryAcceptInviteAlreadyMemberDoesNotConsume(t *testing.T) {
	ctx := context.Background()
	repo := NewMemory()
	owner, ws := seedMemoryUserWorkspace(t, repo)
	now := time.Now()
	if _, err := repo.CreateInvite(ctx, domain.Invite{
		ID: "invite-1", WorkspaceID: ws.ID, Email: owner.Email,
		Role: domain.RoleAdmin, TokenHash: "hash-token",
		ExpiresAt: now.Add(24 * time.Hour), CreatedBy: owner.ID, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AcceptInvite(ctx, "hash-token", owner.ID, now); err != ErrConflict {
		t.Fatalf("accept saat sudah member = %v, mau ErrConflict", err)
	}
	invite, err := repo.GetInviteByTokenHash(ctx, "hash-token")
	if err != nil {
		t.Fatal(err)
	}
	if invite.AcceptedAt != nil {
		t.Error("undangan tidak boleh terkonsumsi saat sudah member")
	}
}
