ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS input_usage_correction_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS input_usage_allowance_percent INTEGER NOT NULL DEFAULT 100
        CHECK (input_usage_allowance_percent BETWEEN 0 AND 10000);
