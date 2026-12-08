-- Only opt-in encrypted-context failures populate these columns. Keep the
-- snapshot and its owning error atomic through both single and batch inserts.
ALTER TABLE ops_error_logs
    ADD COLUMN IF NOT EXISTS session_snapshot TEXT,
    ADD COLUMN IF NOT EXISTS session_snapshot_expires_at TIMESTAMPTZ;
