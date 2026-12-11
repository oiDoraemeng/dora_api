ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS max_rate_multiplier double precision;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_max_rate_multiplier_valid
CHECK (max_rate_multiplier IS NULL OR (max_rate_multiplier >= 0 AND max_rate_multiplier < 'Infinity'::float8));
