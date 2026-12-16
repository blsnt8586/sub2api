CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_cyber_shrine_offerings_record_order
    ON cyber_shrine_offerings (reward_day DESC, created_at DESC, user_id DESC);
