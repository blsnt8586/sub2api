CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_session_snapshot_expiry
    ON ops_error_logs (session_snapshot_expires_at, id)
    WHERE session_snapshot_expires_at IS NOT NULL;
