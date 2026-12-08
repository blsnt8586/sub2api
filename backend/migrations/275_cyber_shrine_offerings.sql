CREATE TABLE IF NOT EXISTS cyber_shrine_offerings (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reward_day DATE NOT NULL,
    guardian TEXT NOT NULL CHECK (guardian IN ('gpt','claude','gemini','deepseek')),
    fortune SMALLINT NOT NULL CHECK (fortune >= 0),
    amount NUMERIC(20,8) NOT NULL CHECK (amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, reward_day)
);
