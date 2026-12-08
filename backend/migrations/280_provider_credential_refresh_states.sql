-- Management login health is separate from linked model API-key health.
CREATE TABLE IF NOT EXISTS provider_credential_refresh_states (
    provider_id BIGINT PRIMARY KEY REFERENCES sub2api_providers(id) ON DELETE CASCADE,
    credential_version TEXT NOT NULL,
    requires_reimport BOOLEAN NOT NULL DEFAULT FALSE,
    failures INTEGER NOT NULL DEFAULT 0,
    retry_at TIMESTAMPTZ NOT NULL,
    error_code TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
