package repository

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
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

const txColumns = `id, merchant, to_char(date, 'YYYY-MM-DD'), category,
	subtotal, tax, discount, total, payment_method, source, created_at`

func scanTransaction(row pgx.Row) (domain.Transaction, error) {
	var tx domain.Transaction
	var category string
	err := row.Scan(&tx.ID, &tx.Merchant, &tx.Date, &category,
		&tx.Subtotal, &tx.Tax, &tx.Discount, &tx.Total,
		&tx.PaymentMethod, &tx.Source, &tx.CreatedAt)
	tx.Category = domain.Category(category)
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

func (p *Postgres) List(ctx context.Context, filter Filter) ([]domain.Transaction, error) {
	conditions := []string{}
	args := []any{}
	if filter.Month != "" {
		args = append(args, filter.Month)
		conditions = append(conditions, fmt.Sprintf("to_char(date, 'YYYY-MM') = $%d", len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
	}
	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%")
		conditions = append(conditions, fmt.Sprintf("merchant ILIKE $%d", len(args)))
	}
	query := `SELECT ` + txColumns + ` FROM transactions`
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY date DESC, created_at DESC"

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

func (p *Postgres) Get(ctx context.Context, id string) (domain.Transaction, error) {
	row := p.pool.QueryRow(ctx, `SELECT `+txColumns+` FROM transactions WHERE id = $1`, id)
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

func (p *Postgres) Create(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	dbTx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer func() { _ = dbTx.Rollback(ctx) }()

	err = dbTx.QueryRow(ctx,
		`INSERT INTO transactions (id, merchant, date, category, subtotal, tax, discount, total, payment_method, source)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING created_at`,
		tx.ID, tx.Merchant, tx.Date, string(tx.Category), tx.Subtotal, tx.Tax,
		tx.Discount, tx.Total, tx.PaymentMethod, tx.Source).Scan(&tx.CreatedAt)
	if err != nil {
		return domain.Transaction{}, err
	}
	for _, item := range tx.Items {
		if _, err := dbTx.Exec(ctx,
			`INSERT INTO transaction_items (transaction_id, name, qty, unit_price, subtotal)
			 VALUES ($1, $2, $3, $4, $5)`,
			tx.ID, item.Name, item.Qty, item.UnitPrice, item.Subtotal()); err != nil {
			return domain.Transaction{}, err
		}
	}
	if err := dbTx.Commit(ctx); err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (p *Postgres) Delete(ctx context.Context, id string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM transactions WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Postgres) Count(ctx context.Context) (int, error) {
	var count int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM transactions`).Scan(&count)
	return count, err
}
