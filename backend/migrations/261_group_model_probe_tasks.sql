-- One private latest reasoning task per saved key. No API key secrets or prompts.
CREATE TABLE IF NOT EXISTS group_model_probe_tasks (
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
 task_id VARCHAR(64) NOT NULL,
 payload JSONB NOT NULL,
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY(user_id,key_id)
);
