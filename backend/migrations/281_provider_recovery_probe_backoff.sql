-- Persist recovery pacing across runner restarts; existing quarantines start
-- with a fresh streak. Do not alter account ownership or release any block.
ALTER TABLE provider_account_hybrid_health
    ADD COLUMN IF NOT EXISTS probe_failures INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS probe_failure_class TEXT NOT NULL DEFAULT '';
