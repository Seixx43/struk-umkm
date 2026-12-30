// Package repository mendefinisikan kontrak penyimpanan StrukKu.
// Implementasi utama adalah PostgreSQL (postgres.go); implementasi
// in-memory (memory.go) dipakai unit test handler tanpa database.
//
// Semua operasi transaksi/budget/audit WAJIB menerima workspaceID dan
// menyaring berdasarkan workspace itu. Isolasi antar-tenant adalah
// properti keamanan utama: ID dari workspace lain harus terlihat
// persis seperti ID yang tidak ada (ErrNotFound).
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

var (
	ErrNotFound = errors.New("data tidak ditemukan")
	ErrConflict = errors.New("data sudah ada")
)

type Filter struct {
	Month    string // "YYYY-MM", kosong = semua
	Category string
	Query    string // pencarian nama merchant
	Status   string // pending/approved/rejected, kosong = semua
}

type Repository interface {
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUserByID(ctx context.Context, id string) (domain.User, error)
	CreateSession(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error
	GetSessionUser(ctx context.Context, tokenHash string) (domain.User, time.Time, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	CreateWorkspace(ctx context.Context, ws domain.Workspace, ownerID string) (domain.Workspace, error)
	GetWorkspace(ctx context.Context, id string) (domain.Workspace, error)
	ListWorkspacesForUser(ctx context.Context, userID string) ([]domain.WorkspaceMembership, error)
	GetMembership(ctx context.Context, workspaceID, userID string) (domain.Role, error)
	ListMembers(ctx context.Context, workspaceID string) ([]domain.Member, error)
	AddMember(ctx context.Context, workspaceID, userID string, role domain.Role) error
	UpdateMemberRole(ctx context.Context, workspaceID, userID string, role domain.Role) error
	RemoveMember(ctx context.Context, workspaceID, userID string) error
	CountOwners(ctx context.Context, workspaceID string) (int, error)

	ListTransactions(ctx context.Context, workspaceID string, filter Filter) ([]domain.Transaction, error)
	GetTransaction(ctx context.Context, workspaceID, id string) (domain.Transaction, error)
	CreateTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	UpdateTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	DeleteTransaction(ctx context.Context, workspaceID, id string) error

	ListBudgets(ctx context.Context, workspaceID, period string) ([]domain.Budget, error)
	CreateBudget(ctx context.Context, budget domain.Budget) (domain.Budget, error)
	UpdateBudget(ctx context.Context, budget domain.Budget) (domain.Budget, error)
	DeleteBudget(ctx context.Context, workspaceID, id string) error

	CreateAudit(ctx context.Context, log domain.AuditLog) error
	ListAudit(ctx context.Context, workspaceID string, limit int) ([]domain.AuditLog, error)

	// --- Phase 2: undangan ---
	CreateInvite(ctx context.Context, invite domain.Invite) (domain.Invite, error)
	// ListPendingInvites: belum diterima/dicabut dan belum kedaluwarsa.
	ListPendingInvites(ctx context.Context, workspaceID string, now time.Time) ([]domain.Invite, error)
	// RevokeInvite mencabut undangan pending di workspace itu.
	// ErrNotFound bila tidak ada di workspace itu; ErrConflict bila
	// sudah diterima/dicabut sebelumnya.
	RevokeInvite(ctx context.Context, workspaceID, id string, now time.Time) (domain.Invite, error)
	GetInviteByTokenHash(ctx context.Context, tokenHash string) (domain.Invite, error)
	// AcceptInvite menerima undangan secara atomik (sekali pakai,
	// aman dari race): menandai accepted_at hanya bila masih pending
	// dan belum kedaluwarsa, lalu menambahkan member dalam transaksi
	// yang sama. ErrConflict bila undangan sudah tidak pending atau
	// user sudah member — dalam kedua kasus undangan TIDAK terkonsumsi
	// oleh kegagalan "sudah member" (rollback).
	AcceptInvite(ctx context.Context, tokenHash, userID string, now time.Time) (domain.Invite, error)

	// --- Phase 2: antrean ekstraksi ---
	CreateJob(ctx context.Context, job domain.ExtractionJob) (domain.ExtractionJob, error)
	GetJob(ctx context.Context, workspaceID, id string) (domain.ExtractionJob, error)
	// ClaimNextJob mengklaim job queued tertua secara atomik:
	// status -> processing, attempts++, started_at = now.
	// found=false bila antrean kosong. Dua klaim bersamaan tidak
	// pernah mendapat job yang sama.
	ClaimNextJob(ctx context.Context, now time.Time) (job domain.ExtractionJob, found bool, err error)
	CompleteJob(ctx context.Context, id string, resultJSON []byte, now time.Time) error
	FailJob(ctx context.Context, id, message string, now time.Time) error
	// RetryJob mengembalikan job failed ke queued secara kondisional
	// (status masih failed dan attempts < maxAttempts); ErrConflict
	// bila syarat itu tidak lagi terpenuhi.
	RetryJob(ctx context.Context, workspaceID, id string, maxAttempts int, now time.Time) (domain.ExtractionJob, error)
}
