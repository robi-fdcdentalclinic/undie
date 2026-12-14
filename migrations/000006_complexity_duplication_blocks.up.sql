-- Add per-file duplicated block span details for Code Viewer drill-down.

ALTER TABLE components
    ADD COLUMN IF NOT EXISTS duplicated_blocks JSONB NOT NULL DEFAULT '[]'::jsonb;
