-- Optional diagnostics; historical records and legacy routing remain unchanged.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS routing_trace JSONB;
ALTER TABLE ops_error_logs ADD COLUMN IF NOT EXISTS routing_trace JSONB;
