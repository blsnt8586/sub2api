ALTER TABLE ops_error_logs ADD COLUMN IF NOT EXISTS scheduling_diagnostics JSONB;
