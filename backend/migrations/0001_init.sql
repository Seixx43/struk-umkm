-- Skema awal StrukKu. Uang integer rupiah (BIGINT), tidak pernah float.
CREATE TABLE IF NOT EXISTS transactions (
    id             UUID PRIMARY KEY,
    merchant       TEXT NOT NULL,
    date           DATE NOT NULL,
    category       TEXT NOT NULL,
    subtotal       BIGINT NOT NULL DEFAULT 0,
    tax            BIGINT NOT NULL DEFAULT 0,
    discount       BIGINT NOT NULL DEFAULT 0,
    total          BIGINT NOT NULL CHECK (total > 0),
    payment_method TEXT NOT NULL DEFAULT 'Tunai',
    source         TEXT NOT NULL DEFAULT 'manual',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS transaction_items (
    id             BIGSERIAL PRIMARY KEY,
    transaction_id UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    qty            INTEGER NOT NULL CHECK (qty > 0),
    unit_price     BIGINT NOT NULL CHECK (unit_price >= 0),
    subtotal       BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transactions_date ON transactions (date DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_category ON transactions (category);
CREATE INDEX IF NOT EXISTS idx_transaction_items_tx ON transaction_items (transaction_id);
