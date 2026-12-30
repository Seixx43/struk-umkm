package repository

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
	"github.com/Seixx43/struk-umkm/backend/migrations"
)

// Postgres adalah implementasi Repository berbasis PostgreSQL via pgxpool.
type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(ctx context.Context, databaseURL string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("membuat pool PostgreSQL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("menghubungi PostgreSQL: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

// Migrate menjalankan migrasi SQL berversi dari embed FS secara idempoten,
// tercatat di tabel schema_migrations. Tanpa tool migrasi eksternal.
func (p *Postgres) Migrate(ctx context.Context) error {
	if _, err := p.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("membuat tabel schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		err := p.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&applied)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		sqlBytes, err := migrations.FS.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := p.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("menjalankan migrasi %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// --- Users & sessions ---

func (p *Postgres) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	err := p.pool.QueryRow(ctx,
		`INSERT INTO users (id, name, email, password_hash) VALUES ($1, $2, lower($3), $4)
		 RETURNING email, created_at`,
		user.ID, user.Name, user.Email, user.PasswordHash).Scan(&user.Email, &user.CreatedAt)
	if isUniqueViolation(err) {
		return domain.User{}, ErrConflict
	}
	return user, err
}

func scanUser(row pgx.Row) (domain.User, error) {
	var user domain.User
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return user, err
}

const userColumns = `id, name, email, password_hash, created_at`

func (p *Postgres) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(p.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = lower($1)`, email))
}

func (p *Postgres) GetUserByID(ctx context.Context, id string) (domain.User, error) {
	return scanUser(p.pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

func (p *Postgres) CreateSession(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	return err
}

func (p *Postgres) GetSessionUser(ctx context.Context, tokenHash string) (domain.User, time.Time, error) {
	var user domain.User
	var expiresAt time.Time
	err := p.pool.QueryRow(ctx,
		`SELECT u.id, u.name, u.email, u.password_hash, u.created_at, s.expires_at
		 FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = $1`,
		tokenHash).Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &user.CreatedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, time.Time{}, ErrNotFound
	}
	return user, expiresAt, err
}

func (p *Postgres) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// --- Workspaces & members ---

func (p *Postgres) CreateWorkspace(ctx context.Context, ws domain.Workspace, ownerID string) (domain.Workspace, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Workspace{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = tx.QueryRow(ctx,
		`INSERT INTO workspaces (id, name) VALUES ($1, $2) RETURNING created_at`,
		ws.ID, ws.Name).Scan(&ws.CreatedAt)
	if isUniqueViolation(err) {
		return domain.Workspace{}, ErrConflict
	}
	if err != nil {
		return domain.Workspace{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner')`,
		ws.ID, ownerID); err != nil {
		return domain.Workspace{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Workspace{}, err
	}
	return ws, nil
}

func (p *Postgres) GetWorkspace(ctx context.Context, id string) (domain.Workspace, error) {
	var ws domain.Workspace
	err := p.pool.QueryRow(ctx,
		`SELECT id, name, created_at FROM workspaces WHERE id = $1`, id).
		Scan(&ws.ID, &ws.Name, &ws.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Workspace{}, ErrNotFound
	}
	return ws, err
}

func (p *Postgres) ListWorkspacesForUser(ctx context.Context, userID string) ([]domain.WorkspaceMembership, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT w.id, w.name, w.created_at, m.role
		 FROM workspace_members m JOIN workspaces w ON w.id = m.workspace_id
		 WHERE m.user_id = $1 ORDER BY w.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.WorkspaceMembership{}
	for rows.Next() {
		var item domain.WorkspaceMembership
		var role string
		if err := rows.Scan(&item.ID, &item.Name, &item.CreatedAt, &role); err != nil {
			return nil, err
		}
		item.Role = domain.Role(role)
		result = append(result, item)
	}
	return result, rows.Err()
}

func (p *Postgres) GetMembership(ctx context.Context, workspaceID, userID string) (domain.Role, error) {
	var role string
	err := p.pool.QueryRow(ctx,
		`SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return domain.Role(role), err
}

func (p *Postgres) ListMembers(ctx context.Context, workspaceID string) ([]domain.Member, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT u.id, u.name, u.email, m.role, m.created_at
		 FROM workspace_members m JOIN users u ON u.id = m.user_id
		 WHERE m.workspace_id = $1 ORDER BY m.created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Member{}
	for rows.Next() {
		var member domain.Member
		var role string
		if err := rows.Scan(&member.UserID, &member.Name, &member.Email, &role, &member.CreatedAt); err != nil {
			return nil, err
		}
		member.Role = domain.Role(role)
		result = append(result, member)
	}
	return result, rows.Err()
}

func (p *Postgres) AddMember(ctx context.Context, workspaceID, userID string, role domain.Role) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, $3)`,
		workspaceID, userID, string(role))
	if isUniqueViolation(err) {
		return ErrConflict
	}
	return err
}

func (p *Postgres) UpdateMemberRole(ctx context.Context, workspaceID, userID string, role domain.Role) error {
	tag, err := p.pool.Exec(ctx,
		`UPDATE workspace_members SET role = $3 WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID, string(role))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) RemoveMember(ctx context.Context, workspaceID, userID string) error {
	tag, err := p.pool.Exec(ctx,
		`DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) CountOwners(ctx context.Context, workspaceID string) (int, error) {
	var count int
	err := p.pool.QueryRow(ctx,
		`SELECT count(*) FROM workspace_members WHERE workspace_id = $1 AND role = 'owner'`,
		workspaceID).Scan(&count)
	return count, err
}

// --- Transactions (selalu ter-scope workspace) ---

const txColumns = `id, merchant, to_char(date, 'YYYY-MM-DD'), category,
	subtotal, tax, discount, total, payment_method, source, workspace_id,
	COALESCE(created_by::text, ''), status, COALESCE(reviewed_by::text, ''),
	reviewed_at, created_at, receipt_key, receipt_content_type, receipt_size,
	COALESCE(extraction_job_id::text, '')`

func scanTransaction(row pgx.Row) (domain.Transaction, error) {
	var tx domain.Transaction
	var category, status string
	err := row.Scan(&tx.ID, &tx.Merchant, &tx.Date, &category,
		&tx.Subtotal, &tx.Tax, &tx.Discount, &tx.Total,
		&tx.PaymentMethod, &tx.Source, &tx.WorkspaceID, &tx.CreatedBy,
		&status, &tx.ReviewedBy, &tx.ReviewedAt, &tx.CreatedAt,
		&tx.ReceiptKey, &tx.ReceiptContentType, &tx.ReceiptSize, &tx.ExtractionJobID)
	tx.Category = domain.Category(category)
	tx.Status = domain.TxStatus(status)
	return tx, err
}

func (p *Postgres) loadItems(ctx context.Context, txs []domain.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	ids := make([]string, len(txs))
	index := make(map[string]int, len(txs))
	for i, tx := range txs {
		ids[i] = tx.ID
		index[tx.ID] = i
		txs[i].Items = []domain.Item{}
	}
	rows, err := p.pool.Query(ctx,
		`SELECT transaction_id, name, qty, unit_price FROM transaction_items
		 WHERE transaction_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var txID string
		var item domain.Item
		if err := rows.Scan(&txID, &item.Name, &item.Qty, &item.UnitPrice); err != nil {
			return err
		}
		i := index[txID]
		txs[i].Items = append(txs[i].Items, item)
	}
	return rows.Err()
}

func (p *Postgres) ListTransactions(ctx context.Context, workspaceID string, filter Filter) ([]domain.Transaction, error) {
	conditions := []string{"workspace_id = $1"}
	args := []any{workspaceID}
	if filter.Month != "" {
		args = append(args, filter.Month)
		conditions = append(conditions, fmt.Sprintf("to_char(date, 'YYYY-MM') = $%d", len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%")
		conditions = append(conditions, fmt.Sprintf("merchant ILIKE $%d", len(args)))
	}
	query := `SELECT ` + txColumns + ` FROM transactions WHERE ` +
		strings.Join(conditions, " AND ") + " ORDER BY date DESC, created_at DESC"

	rows, err := p.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	txs := []domain.Transaction{}
	for rows.Next() {
		tx, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		txs = append(txs, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := p.loadItems(ctx, txs); err != nil {
		return nil, err
	}
	return txs, nil
}

func (p *Postgres) GetTransaction(ctx context.Context, workspaceID, id string) (domain.Transaction, error) {
	row := p.pool.QueryRow(ctx,
		`SELECT `+txColumns+` FROM transactions WHERE workspace_id = $1 AND id = $2`,
		workspaceID, id)
	tx, err := scanTransaction(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Transaction{}, ErrNotFound
	}
	if err != nil {
		return domain.Transaction{}, err
	}
	txs := []domain.Transaction{tx}
	if err := p.loadItems(ctx, txs); err != nil {
		return domain.Transaction{}, err
	}
	return txs[0], nil
}

func insertItems(ctx context.Context, tx pgx.Tx, transaction domain.Transaction) error {
	for _, item := range transaction.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO transaction_items (transaction_id, name, qty, unit_price, subtotal)
			 VALUES ($1, $2, $3, $4, $5)`,
			transaction.ID, item.Name, item.Qty, item.UnitPrice, item.Subtotal()); err != nil {
			return err
		}
	}
	return nil
}

func (p *Postgres) CreateTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	dbTx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	err = dbTx.QueryRow(ctx,
		`INSERT INTO transactions (id, merchant, date, category, subtotal, tax, discount,
			total, payment_method, source, workspace_id, created_by, status, reviewed_by, reviewed_at,
			receipt_key, receipt_content_type, receipt_size, extraction_job_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
		 RETURNING created_at`,
		tx.ID, tx.Merchant, tx.Date, string(tx.Category), tx.Subtotal, tx.Tax,
		tx.Discount, tx.Total, tx.PaymentMethod, tx.Source, tx.WorkspaceID,
		nullableString(tx.CreatedBy), string(tx.Status),
		nullableString(tx.ReviewedBy), tx.ReviewedAt,
		tx.ReceiptKey, tx.ReceiptContentType, tx.ReceiptSize,
		nullableString(tx.ExtractionJobID)).Scan(&tx.CreatedAt)
	if isUniqueViolation(err) {
		return domain.Transaction{}, ErrConflict
	}
	if err != nil {
		return domain.Transaction{}, err
	}
	if err := insertItems(ctx, dbTx, tx); err != nil {
		return domain.Transaction{}, err
	}
	if err := dbTx.Commit(ctx); err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (p *Postgres) UpdateTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	dbTx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	tag, err := dbTx.Exec(ctx,
		`UPDATE transactions SET merchant = $3, date = $4, category = $5, subtotal = $6,
			tax = $7, discount = $8, total = $9, payment_method = $10, source = $11,
			status = $12, reviewed_by = $13, reviewed_at = $14
		 WHERE workspace_id = $1 AND id = $2`,
		tx.WorkspaceID, tx.ID, tx.Merchant, tx.Date, string(tx.Category), tx.Subtotal,
		tx.Tax, tx.Discount, tx.Total, tx.PaymentMethod, tx.Source, string(tx.Status),
		nullableString(tx.ReviewedBy), tx.ReviewedAt)
	if err != nil {
		return domain.Transaction{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.Transaction{}, ErrNotFound
	}
	if _, err := dbTx.Exec(ctx,
		`DELETE FROM transaction_items WHERE transaction_id = $1`, tx.ID); err != nil {
		return domain.Transaction{}, err
	}
	if err := insertItems(ctx, dbTx, tx); err != nil {
		return domain.Transaction{}, err
	}
	if err := dbTx.Commit(ctx); err != nil {
		return domain.Transaction{}, err
	}
	return p.GetTransaction(ctx, tx.WorkspaceID, tx.ID)
}

func (p *Postgres) DeleteTransaction(ctx context.Context, workspaceID, id string) error {
	tag, err := p.pool.Exec(ctx,
		`DELETE FROM transactions WHERE workspace_id = $1 AND id = $2`, workspaceID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Budgets ---

const budgetColumns = `id, workspace_id, category, period, limit_amount, created_at, updated_at`

func scanBudget(row pgx.Row) (domain.Budget, error) {
	var budget domain.Budget
	var category string
	err := row.Scan(&budget.ID, &budget.WorkspaceID, &category, &budget.Period,
		&budget.LimitAmount, &budget.CreatedAt, &budget.UpdatedAt)
	budget.Category = domain.Category(category)
	return budget, err
}

func (p *Postgres) ListBudgets(ctx context.Context, workspaceID, period string) ([]domain.Budget, error) {
	query := `SELECT ` + budgetColumns + ` FROM budgets WHERE workspace_id = $1`
	args := []any{workspaceID}
	if period != "" {
		args = append(args, period)
		query += ` AND period = $2`
	}
	query += ` ORDER BY category`
	rows, err := p.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Budget{}
	for rows.Next() {
		budget, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, budget)
	}
	return result, rows.Err()
}

func (p *Postgres) CreateBudget(ctx context.Context, budget domain.Budget) (domain.Budget, error) {
	created, err := scanBudget(p.pool.QueryRow(ctx,
		`INSERT INTO budgets (id, workspace_id, category, period, limit_amount)
		 VALUES ($1, $2, $3, $4, $5) RETURNING `+budgetColumns,
		budget.ID, budget.WorkspaceID, string(budget.Category), budget.Period, budget.LimitAmount))
	if isUniqueViolation(err) {
		return domain.Budget{}, ErrConflict
	}
	return created, err
}

func (p *Postgres) UpdateBudget(ctx context.Context, budget domain.Budget) (domain.Budget, error) {
	updated, err := scanBudget(p.pool.QueryRow(ctx,
		`UPDATE budgets SET category = $3, period = $4, limit_amount = $5, updated_at = now()
		 WHERE workspace_id = $1 AND id = $2 RETURNING `+budgetColumns,
		budget.WorkspaceID, budget.ID, string(budget.Category), budget.Period, budget.LimitAmount))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Budget{}, ErrNotFound
	}
	if isUniqueViolation(err) {
		return domain.Budget{}, ErrConflict
	}
	return updated, err
}

func (p *Postgres) DeleteBudget(ctx context.Context, workspaceID, id string) error {
	tag, err := p.pool.Exec(ctx,
		`DELETE FROM budgets WHERE workspace_id = $1 AND id = $2`, workspaceID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Audit ---

func (p *Postgres) CreateAudit(ctx context.Context, log domain.AuditLog) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO audit_logs (id, workspace_id, actor_id, action, entity_type, entity_id, detail)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		log.ID, log.WorkspaceID, nullableString(log.ActorID), log.Action,
		log.EntityType, log.EntityID, log.Detail)
	return err
}

func (p *Postgres) ListAudit(ctx context.Context, workspaceID string, limit int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := p.pool.Query(ctx,
		`SELECT a.id, a.workspace_id, COALESCE(a.actor_id::text, ''), COALESCE(u.name, ''),
			a.action, a.entity_type, a.entity_id, a.detail, a.created_at
		 FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_id
		 WHERE a.workspace_id = $1 ORDER BY a.created_at DESC LIMIT $2`,
		workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.AuditLog{}
	for rows.Next() {
		var log domain.AuditLog
		if err := rows.Scan(&log.ID, &log.WorkspaceID, &log.ActorID, &log.ActorName,
			&log.Action, &log.EntityType, &log.EntityID, &log.Detail, &log.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, log)
	}
	return result, rows.Err()
}
