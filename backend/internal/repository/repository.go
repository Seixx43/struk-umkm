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
}
