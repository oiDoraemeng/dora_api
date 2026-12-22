CREATE TABLE IF NOT EXISTS group_model_probe_results (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    model VARCHAR(200) NOT NULL,
    mode VARCHAR(16) NOT NULL CHECK (mode IN ('candy', 'pelican')),
    status VARCHAR(16) NOT NULL CHECK (status IN ('success', 'error')),
    text TEXT NOT NULL CHECK (octet_length(text) <= 2097152),
    tokens BIGINT CHECK (tokens >= 0),
    elapsed_ms BIGINT NOT NULL CHECK (elapsed_ms >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_group_model_probe_results_lookup
    ON group_model_probe_results (group_id, model, created_at DESC, id DESC);
