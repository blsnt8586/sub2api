-- Raw upstream cache evidence is independent from billing token adjustments.
-- Existing accounts remain opt-in through policy.cache_protection.enabled.
CREATE TABLE IF NOT EXISTS provider_cache_usage_samples (
    id BIGSERIAL PRIMARY KEY,
    provider_id BIGINT NOT NULL REFERENCES sub2api_providers(id) ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL,
    request_id TEXT NOT NULL,
    binding TEXT NOT NULL,
    session_hash TEXT NOT NULL,
    model TEXT NOT NULL,
    requested_model TEXT NOT NULL DEFAULT '',
    input_tokens BIGINT NOT NULL CHECK (input_tokens > 0),
    cache_read_tokens BIGINT NOT NULL CHECK (cache_read_tokens >= 0 AND cache_read_tokens <= input_tokens),
    created_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ NOT NULL CHECK (started_at <= created_at),
    UNIQUE (request_id, api_key_id)
);
CREATE INDEX IF NOT EXISTS idx_provider_cache_samples_account_time ON provider_cache_usage_samples(account_id, created_at, id);
CREATE INDEX IF NOT EXISTS idx_provider_cache_samples_time ON provider_cache_usage_samples(created_at);
CREATE TABLE IF NOT EXISTS provider_cache_protection_states (
    account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    provider_id BIGINT NOT NULL REFERENCES sub2api_providers(id) ON DELETE CASCADE,
    generation TEXT NOT NULL,
    phase TEXT NOT NULL DEFAULT 'observing' CHECK (phase IN ('observing','suspect','cooling','probation')),
    observe_since TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_sample_id BIGINT NOT NULL DEFAULT 0,
    last_batch_at TIMESTAMPTZ,
    low_batches INT NOT NULL DEFAULT 0,
    cooldown_until TIMESTAMPTZ,
    block_reason TEXT NOT NULL DEFAULT '',
    hit_rate DOUBLE PRECISION,
    sample_count INT NOT NULL DEFAULT 0,
    input_tokens BIGINT NOT NULL DEFAULT 0,
    session_count INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_provider_cache_states_provider ON provider_cache_protection_states(provider_id);
