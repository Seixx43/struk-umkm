package repository

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Memory adalah Repository in-memory untuk unit test handler,
// supaya go test tetap jalan tanpa database. Semantik isolasi
// workspace sama persis dengan implementasi PostgreSQL.
type Memory struct {
	mu         sync.Mutex
	users      map[string]domain.User
	byEmail    map[string]string
	sessions   map[string]memorySession
	workspaces map[string]domain.Workspace
	members    map[string]map[string]domain.Member // workspaceID -> userID -> member
	txs        map[string]domain.Transaction
	budgets    map[string]domain.Budget
	audits     []domain.AuditLog
	invites    map[string]domain.Invite
	jobs       map[string]domain.ExtractionJob
}

type memorySession struct {
	userID    string
	expiresAt time.Time
}

func NewMemory() *Memory {
	return &Memory{
		users:      map[string]domain.User{},
		byEmail:    map[string]string{},
		sessions:   map[string]memorySession{},
		workspaces: map[string]domain.Workspace{},
		members:    map[string]map[string]domain.Member{},
		txs:        map[string]domain.Transaction{},
		budgets:    map[string]domain.Budget{},
		invites:    map[string]domain.Invite{},
		jobs:       map[string]domain.ExtractionJob{},
	}
}

func (m *Memory) CreateUser(_ context.Context, user domain.User) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	email := strings.ToLower(user.Email)
	if _, exists := m.byEmail[email]; exists {
		return domain.User{}, ErrConflict
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now()
	}
	user.Email = email
	m.users[user.ID] = user
	m.byEmail[email] = user.ID
	return user, nil
}

func (m *Memory) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byEmail[strings.ToLower(email)]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	return m.users[id], nil
}

func (m *Memory) GetUserByID(_ context.Context, id string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[id]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	return user, nil
}

func (m *Memory) CreateSession(_ context.Context, tokenHash, userID string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[tokenHash] = memorySession{userID: userID, expiresAt: expiresAt}
	return nil
}

func (m *Memory) GetSessionUser(_ context.Context, tokenHash string) (domain.User, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[tokenHash]
	if !ok {
		return domain.User{}, time.Time{}, ErrNotFound
	}
	user, ok := m.users[session.userID]
	if !ok {
		return domain.User{}, time.Time{}, ErrNotFound
	}
	return user, session.expiresAt, nil
}

func (m *Memory) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}

func (m *Memory) CreateWorkspace(_ context.Context, ws domain.Workspace, ownerID string) (domain.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.workspaces[ws.ID]; exists {
		return domain.Workspace{}, ErrConflict
	}
	owner, ok := m.users[ownerID]
	if !ok {
		return domain.Workspace{}, ErrNotFound
	}
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now()
	}
	m.workspaces[ws.ID] = ws
	m.members[ws.ID] = map[string]domain.Member{
		ownerID: {UserID: ownerID, Name: owner.Name, Email: owner.Email, Role: domain.RoleOwner, CreatedAt: time.Now()},
	}
	return ws, nil
}

func (m *Memory) GetWorkspace(_ context.Context, id string) (domain.Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ws, ok := m.workspaces[id]
	if !ok {
		return domain.Workspace{}, ErrNotFound
	}
	return ws, nil
}

func (m *Memory) ListWorkspacesForUser(_ context.Context, userID string) ([]domain.WorkspaceMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.WorkspaceMembership{}
	for wsID, members := range m.members {
		if member, ok := members[userID]; ok {
			result = append(result, domain.WorkspaceMembership{Workspace: m.workspaces[wsID], Role: member.Role})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	return result, nil
}

func (m *Memory) GetMembership(_ context.Context, workspaceID, userID string) (domain.Role, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	member, ok := m.members[workspaceID][userID]
	if !ok {
		return "", ErrNotFound
	}
	return member.Role, nil
}

func (m *Memory) ListMembers(_ context.Context, workspaceID string) ([]domain.Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.Member{}
	for _, member := range m.members[workspaceID] {
		result = append(result, member)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	return result, nil
}

func (m *Memory) AddMember(_ context.Context, workspaceID, userID string, role domain.Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	if _, ok := m.workspaces[workspaceID]; !ok {
		return ErrNotFound
	}
	if m.members[workspaceID] == nil {
		m.members[workspaceID] = map[string]domain.Member{}
	}
	if _, exists := m.members[workspaceID][userID]; exists {
		return ErrConflict
	}
	m.members[workspaceID][userID] = domain.Member{
		UserID: userID, Name: user.Name, Email: user.Email, Role: role, CreatedAt: time.Now(),
	}
	return nil
}

func (m *Memory) UpdateMemberRole(_ context.Context, workspaceID, userID string, role domain.Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	member, ok := m.members[workspaceID][userID]
	if !ok {
		return ErrNotFound
	}
	member.Role = role
	m.members[workspaceID][userID] = member
	return nil
}

func (m *Memory) RemoveMember(_ context.Context, workspaceID, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.members[workspaceID][userID]; !ok {
		return ErrNotFound
	}
	delete(m.members[workspaceID], userID)
	return nil
}

func (m *Memory) CountOwners(_ context.Context, workspaceID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, member := range m.members[workspaceID] {
		if member.Role == domain.RoleOwner {
			count++
		}
	}
	return count, nil
}

func (m *Memory) ListTransactions(_ context.Context, workspaceID string, filter Filter) ([]domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.Transaction{}
	for _, tx := range m.txs {
		if tx.WorkspaceID != workspaceID {
			continue
		}
		if filter.Month != "" && tx.Month() != filter.Month {
			continue
		}
		if filter.Category != "" && string(tx.Category) != filter.Category {
			continue
		}
		if filter.Status != "" && string(tx.Status) != filter.Status {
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

func (m *Memory) GetTransaction(_ context.Context, workspaceID, id string) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, ok := m.txs[id]
	if !ok || tx.WorkspaceID != workspaceID {
		return domain.Transaction{}, ErrNotFound
	}
	return tx, nil
}

func (m *Memory) CreateTransaction(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.txs[tx.ID]; exists {
		return domain.Transaction{}, ErrConflict
	}
	if tx.CreatedAt.IsZero() {
		tx.CreatedAt = time.Now()
	}
	m.txs[tx.ID] = tx
	return tx, nil
}

func (m *Memory) UpdateTransaction(_ context.Context, tx domain.Transaction) (domain.Transaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.txs[tx.ID]
	if !ok || existing.WorkspaceID != tx.WorkspaceID {
		return domain.Transaction{}, ErrNotFound
	}
	tx.CreatedAt = existing.CreatedAt
	// Gambar struk tidak berubah lewat update transaksi (sama seperti
	// implementasi PostgreSQL yang tidak menyentuh kolom receipt_*).
	tx.ReceiptKey = existing.ReceiptKey
	tx.ReceiptContentType = existing.ReceiptContentType
	tx.ReceiptSize = existing.ReceiptSize
	tx.ExtractionJobID = existing.ExtractionJobID
	m.txs[tx.ID] = tx
	return tx, nil
}

func (m *Memory) DeleteTransaction(_ context.Context, workspaceID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, ok := m.txs[id]
	if !ok || tx.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	delete(m.txs, id)
	return nil
}

func (m *Memory) ListBudgets(_ context.Context, workspaceID, period string) ([]domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.Budget{}
	for _, budget := range m.budgets {
		if budget.WorkspaceID == workspaceID && (period == "" || budget.Period == period) {
			result = append(result, budget)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Category < result[j].Category })
	return result, nil
}

func (m *Memory) CreateBudget(_ context.Context, budget domain.Budget) (domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.budgets {
		if existing.WorkspaceID == budget.WorkspaceID &&
			existing.Category == budget.Category && existing.Period == budget.Period {
			return domain.Budget{}, ErrConflict
		}
	}
	now := time.Now()
	if budget.CreatedAt.IsZero() {
		budget.CreatedAt = now
	}
	budget.UpdatedAt = now
	m.budgets[budget.ID] = budget
	return budget, nil
}

func (m *Memory) UpdateBudget(_ context.Context, budget domain.Budget) (domain.Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.budgets[budget.ID]
	if !ok || existing.WorkspaceID != budget.WorkspaceID {
		return domain.Budget{}, ErrNotFound
	}
	for _, other := range m.budgets {
		if other.ID != budget.ID && other.WorkspaceID == budget.WorkspaceID &&
			other.Category == budget.Category && other.Period == budget.Period {
			return domain.Budget{}, ErrConflict
		}
	}
	budget.CreatedAt = existing.CreatedAt
	budget.UpdatedAt = time.Now()
	m.budgets[budget.ID] = budget
	return budget, nil
}

func (m *Memory) DeleteBudget(_ context.Context, workspaceID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	budget, ok := m.budgets[id]
	if !ok || budget.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	delete(m.budgets, id)
	return nil
}

func (m *Memory) CreateAudit(_ context.Context, log domain.AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	if user, ok := m.users[log.ActorID]; ok {
		log.ActorName = user.Name
	}
	m.audits = append(m.audits, log)
	return nil
}

func (m *Memory) ListAudit(_ context.Context, workspaceID string, limit int) ([]domain.AuditLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := []domain.AuditLog{}
	for i := len(m.audits) - 1; i >= 0; i-- {
		if m.audits[i].WorkspaceID == workspaceID {
			result = append(result, m.audits[i])
			if limit > 0 && len(result) >= limit {
				break
			}
		}
	}
	return result, nil
}
