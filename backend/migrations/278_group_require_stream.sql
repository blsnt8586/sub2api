ALTER TABLE groups ADD COLUMN IF NOT EXISTS require_stream boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN groups.require_stream IS '分组生成接口仅允许流式请求';
