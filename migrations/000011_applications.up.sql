-- Migration 000011: Support Application entities alongside Portfolios
ALTER TABLE portfolios ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'portfolio'
    CHECK (kind IN ('portfolio', 'application'));
