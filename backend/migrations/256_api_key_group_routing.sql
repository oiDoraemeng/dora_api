ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS group_routing jsonb NOT NULL DEFAULT '{}'::jsonb;
