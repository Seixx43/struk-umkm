// Package repository mendefinisikan kontrak penyimpanan transaksi.
// Implementasi utama adalah PostgreSQL (postgres.go); implementasi
// in-memory (memory.go) dipakai unit test handler tanpa database.
package repository

import (
	"context"
	"errors"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

var ErrNotFound = errors.New("transaksi tidak ditemukan")

type Filter struct {
	Month    string // "YYYY-MM", kosong = semua
	Category string
	Query    string // pencarian nama merchant
}

type Repository interface {
	List(ctx context.Context, filter Filter) ([]domain.Transaction, error)
	Get(ctx context.Context, id string) (domain.Transaction, error)
	Create(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int, error)
}
