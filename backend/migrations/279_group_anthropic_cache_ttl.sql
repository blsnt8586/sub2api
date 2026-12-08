ALTER TABLE groups ADD COLUMN IF NOT EXISTS anthropic_cache_ttl varchar(2) NOT NULL DEFAULT ''
    CHECK (anthropic_cache_ttl IN ('', '5m', '1h'));
COMMENT ON COLUMN groups.anthropic_cache_ttl IS 'Anthropic 出站缓存 TTL：空字符串不覆写，5m 或 1h';
