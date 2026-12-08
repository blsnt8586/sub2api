CREATE TABLE IF NOT EXISTS token_park_profiles (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    game_name VARCHAR(12) NOT NULL CHECK (char_length(game_name) BETWEEN 2 AND 12),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
