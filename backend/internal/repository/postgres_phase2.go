package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Seixx43/struk-umkm/backend/internal/domain"
)

// Implementasi PostgreSQL Phase 2: undangan + antrean ekstraksi.
// Semantiknya identik dengan memory_phase2.go.

// --- Undangan ---

const inviteColumns = `id, workspace_id, email, role, token_hash, expires_at,
	accepted_at, revoked_at, COALESCE(created_by::text, ''), created_at`

func scanInvite(row pgx.Row) (domain.Invite, error) {
	var invite domain.Invite
	var role string
	err := row.Scan(&invite.ID, &invite.WorkspaceID, &invite.Email, &role,
		&invite.TokenHash, &invite.ExpiresAt, &invite.AcceptedAt,
		&invite.RevokedAt, &invite.CreatedBy, &invite.CreatedAt)
	invite.Role = domain.Role(role)
	return invite, err
}

func (p *Postgres) CreateInvite(ctx context.Context, invite domain.Invite) (domain.Invite, error) {
	created, err := scanInvite(p.pool.QueryRow(ctx,
		`INSERT INTO workspace_invites (id, workspace_id, email, role, token_hash, expires_at, created_by)
		 VALUES ($1, $2, lower($3), $4, $5, $6, $7) RETURNING `+inviteColumns,
		invite.ID, invite.WorkspaceID, invite.Email, string(invite.Role),
		invite.TokenHash, invite.ExpiresAt, nullableString(invite.CreatedBy)))
	if isUniqueViolation(err) {
		return domain.Invite{}, ErrConflict
	}
	return created, err
}

func (p *Postgres) ListPendingInvites(ctx context.Context, workspaceID string, now time.Time) ([]domain.Invite, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT `+inviteColumns+` FROM workspace_invites
		 WHERE workspace_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL
		   AND expires_at > $2
		 ORDER BY created_at DESC`, workspaceID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Invite{}
	for rows.Next() {
		invite, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, invite)
	}
	return result, rows.Err()
}

func (p *Postgres) RevokeInvite(ctx context.Context, workspaceID, id string, now time.Time) (domain.Invite, error) {
	invite, err := scanInvite(p.pool.QueryRow(ctx,
		`UPDATE workspace_invites SET revoked_at = $3
		 WHERE workspace_id = $1 AND id = $2
		   AND accepted_at IS NULL AND revoked_at IS NULL
		 RETURNING `+inviteColumns, workspaceID, id, now))
	if errors.Is(err, pgx.ErrNoRows) {
		// Bedakan tidak ada di workspace ini vs sudah tidak pending.
		var exists bool
		err = p.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM workspace_invites WHERE workspace_id = $1 AND id = $2)`,
			workspaceID, id).Scan(&exists)
		if err != nil {
			return domain.Invite{}, err
		}
		if exists {
			return domain.Invite{}, ErrConflict
		}
		return domain.Invite{}, ErrNotFound
	}
	return invite, err
}

func (p *Postgres) GetInviteByTokenHash(ctx context.Context, tokenHash string) (domain.Invite, error) {
	invite, err := scanInvite(p.pool.QueryRow(ctx,
		`SELECT `+inviteColumns+` FROM workspace_invites WHERE token_hash = $1`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Invite{}, ErrNotFound
	}
	return invite, err
}

// AcceptInvite: UPDATE kondisional dalam satu transaksi adalah
// penjaga sekali-pakai — dari dua penerimaan bersamaan hanya satu
// yang mengubah baris; yang lain melihat 0 baris dan konflik.
// Insert member di transaksi yang sama; bila user ternyata sudah
// member, transaksi rollback sehingga undangan tidak terkonsumsi.
func (p *Postgres) AcceptInvite(ctx context.Context, tokenHash, userID string, now time.Time) (domain.Invite, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.Invite{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	invite, err := scanInvite(tx.QueryRow(ctx,
		`UPDATE workspace_invites SET accepted_at = $2
		 WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL
		   AND expires_at > $2
		 RETURNING `+inviteColumns, tokenHash, now))
	if errors.Is(err, pgx.ErrNoRows) {
		// Token tidak dikenal vs sudah tidak pending.
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM workspace_invites WHERE token_hash = $1)`,
			tokenHash).Scan(&exists); err != nil {
			return domain.Invite{}, err
		}
		if !exists {
			return domain.Invite{}, ErrNotFound
		}
		return domain.Invite{}, ErrConflict
	}
	if err != nil {
		return domain.Invite{}, err
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role)
		 VALUES ($1, $2, $3) ON CONFLICT (workspace_id, user_id) DO NOTHING`,
		invite.WorkspaceID, userID, string(invite.Role))
	if err != nil {
		return domain.Invite{}, err
	}
	if tag.RowsAffected() == 0 {
		// Sudah member: rollback (defer) membatalkan accepted_at.
		return domain.Invite{}, ErrConflict
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Invite{}, err
	}
	return invite, nil
}

// --- Antrean ekstraksi ---

const jobColumns = `id, workspace_id, COALESCE(created_by::text, ''), status,
	storage_key, content_type, size_bytes, original_name,
	COALESCE(result::text, ''), error, attempts,
	created_at, updated_at, started_at, finished_at`

func scanJob(row pgx.Row) (domain.ExtractionJob, error) {
	var job domain.ExtractionJob
	var status, result string
	err := row.Scan(&job.ID, &job.WorkspaceID, &job.CreatedBy, &status,
		&job.StorageKey, &job.ContentType, &job.SizeBytes, &job.OriginalName,
		&result, &job.Error, &job.Attempts,
		&job.CreatedAt, &job.UpdatedAt, &job.StartedAt, &job.FinishedAt)
	job.Status = domain.JobStatus(status)
	if result != "" {
		job.Result = json.RawMessage(result)
	}
	return job, err
}

func (p *Postgres) CreateJob(ctx context.Context, job domain.ExtractionJob) (domain.ExtractionJob, error) {
	if job.Status == "" {
		job.Status = domain.JobQueued
	}
	created, err := scanJob(p.pool.QueryRow(ctx,
		`INSERT INTO extraction_jobs (id, workspace_id, created_by, status, storage_key,
			content_type, size_bytes, original_name)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+jobColumns,
		job.ID, job.WorkspaceID, nullableString(job.CreatedBy), string(job.Status),
		job.StorageKey, job.ContentType, job.SizeBytes, job.OriginalName))
	if isUniqueViolation(err) {
		return domain.ExtractionJob{}, ErrConflict
	}
	return created, err
}

func (p *Postgres) GetJob(ctx context.Context, workspaceID, id string) (domain.ExtractionJob, error) {
	job, err := scanJob(p.pool.QueryRow(ctx,
		`SELECT `+jobColumns+` FROM extraction_jobs WHERE workspace_id = $1 AND id = $2`,
		workspaceID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ExtractionJob{}, ErrNotFound
	}
	return job, err
}

// ClaimNextJob mengklaim job queued tertua dalam satu transaksi:
// SELECT ... FOR UPDATE SKIP LOCKED memastikan worker lain melewati
// baris yang sedang diklaim, lalu UPDATE menandainya processing.
func (p *Postgres) ClaimNextJob(ctx context.Context, now time.Time) (domain.ExtractionJob, bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return domain.ExtractionJob{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id string
	err = tx.QueryRow(ctx,
		`SELECT id FROM extraction_jobs WHERE status = 'queued'
		 ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ExtractionJob{}, false, nil
	}
	if err != nil {
		return domain.ExtractionJob{}, false, err
	}
	job, err := scanJob(tx.QueryRow(ctx,
		`UPDATE extraction_jobs
		 SET status = 'processing', attempts = attempts + 1, error = '',
		     started_at = $2, finished_at = NULL, updated_at = $2
		 WHERE id = $1 RETURNING `+jobColumns, id, now))
	if err != nil {
		return domain.ExtractionJob{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.ExtractionJob{}, false, err
	}
	return job, true, nil
}

func (p *Postgres) CompleteJob(ctx context.Context, id string, resultJSON []byte, now time.Time) error {
	tag, err := p.pool.Exec(ctx,
		`UPDATE extraction_jobs
		 SET status = 'done', result = $2::jsonb, error = '',
		     finished_at = $3, updated_at = $3
		 WHERE id = $1 AND status = 'processing'`,
		id, string(resultJSON), now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

func (p *Postgres) FailJob(ctx context.Context, id, message string, now time.Time) error {
	tag, err := p.pool.Exec(ctx,
		`UPDATE extraction_jobs
		 SET status = 'failed', error = $2, finished_at = $3, updated_at = $3
		 WHERE id = $1 AND status = 'processing'`,
		id, message, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

func (p *Postgres) RetryJob(ctx context.Context, workspaceID, id string, maxAttempts int, now time.Time) (domain.ExtractionJob, error) {
	job, err := scanJob(p.pool.QueryRow(ctx,
		`UPDATE extraction_jobs
		 SET status = 'queued', error = '', started_at = NULL,
		     finished_at = NULL, updated_at = $4
		 WHERE workspace_id = $1 AND id = $2 AND status = 'failed' AND attempts < $3
		 RETURNING `+jobColumns, workspaceID, id, maxAttempts, now))
	if errors.Is(err, pgx.ErrNoRows) {
		// Bedakan job workspace lain/tidak ada vs syarat retry gagal.
		if _, err := p.GetJob(ctx, workspaceID, id); err != nil {
			return domain.ExtractionJob{}, err
		}
		return domain.ExtractionJob{}, ErrConflict
	}
	return job, err
}
