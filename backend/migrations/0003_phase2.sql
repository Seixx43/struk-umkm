-- Phase 2: undangan workspace via token, antrean ekstraksi struk
-- (extraction_jobs), dan gambar struk asli yang melekat ke transaksi.

-- Hanya hash SHA-256 dari token undangan yang disimpan; token mentah
-- ditampilkan sekali saat dibuat. accepted_at/revoked_at menandai
-- undangan tidak lagi pending (sekali pakai).
CREATE TABLE IF NOT EXISTS workspace_invites (
    id           UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email        TEXT NOT NULL,
    role         TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'staff')),
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    accepted_at  TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_invites_workspace_pending
    ON workspace_invites (workspace_id, created_at DESC)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- Antrean ekstraksi: worker mengklaim job queued tertua
-- (FOR UPDATE SKIP LOCKED), attempts naik setiap kali diproses.
CREATE TABLE IF NOT EXISTS extraction_jobs (
    id            UUID PRIMARY KEY,
    workspace_id  UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    created_by    UUID REFERENCES users(id) ON DELETE SET NULL,
    status        TEXT NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued', 'processing', 'done', 'failed')),
    storage_key   TEXT NOT NULL,
    content_type  TEXT NOT NULL,
    size_bytes    BIGINT NOT NULL DEFAULT 0,
    original_name TEXT NOT NULL DEFAULT '',
    result        JSONB,
    error         TEXT NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_jobs_status_created
    ON extraction_jobs (status, created_at);
CREATE INDEX IF NOT EXISTS idx_jobs_workspace
    ON extraction_jobs (workspace_id, created_at DESC);

-- Gambar struk asli per transaksi: salinan objek tersendiri di storage
-- (receipt_key), jadi menghapus satu transaksi tidak merusak transaksi
-- lain yang dibuat dari job ekstraksi yang sama.
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS receipt_key TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS receipt_content_type TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS receipt_size BIGINT NOT NULL DEFAULT 0;
ALTER TABLE transactions ADD COLUMN IF NOT EXISTS extraction_job_id UUID
    REFERENCES extraction_jobs(id) ON DELETE SET NULL;
