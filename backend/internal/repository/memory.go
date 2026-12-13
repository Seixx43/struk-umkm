package repository

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Memory adalah Repository in-memory untuk unit test handler,
// supaya go test tetap jalan tanpa database.
type Memory struct {
	mu  sync.Mutex
	txs map[string]domain.Transaction
}

func NewMemory() *Memory {
	return &Memory{txs: map[string]domain.Transaction{}}
}

func (m *Memory) List(_ context.Context, filter Filter) ([]domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.Transaction{}
	for _, tx := range m.txs {
		if filter.Month != "" && tx.Month() != filter.Month {
			continue
		}
		if filter.Category != "" && string(tx.Category) != filter.Category {
			continue
		}
		if filter.Query != "" &&
			!strings.Contains(strings.ToLower(tx.Merchant), strings.ToLower(filter.Query)) {
			continue
		}
		result = append(result, tx)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Date != result[j].Date {
			return result[i].Date > result[j].Date
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result, nil
}

func (m *Memory) Get(_ context.Context, id string) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, ok := m.txs[id]
	if !ok {
		return domain.Transaction{}, ErrNotFound
	}
	return tx, nil
}

func (m *Memory) Create(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.txs[tx.ID] = tx
	return tx, nil
}

func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.txs[id]; !ok {
		return ErrNotFound
	}
	delete(m.txs, id)
	return nil
}

func (m *Memory) Count(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.txs), nil
}
