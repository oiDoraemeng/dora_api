-- Keep completed private results independently from the latest task snapshot.
CREATE TABLE IF NOT EXISTS group_model_probe_private_results (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
 task_id VARCHAR(64) NOT NULL,
 group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 model VARCHAR(200) NOT NULL,
 question_id VARCHAR(64) NOT NULL,
 text TEXT NOT NULL,
 tokens BIGINT,
 elapsed_ms BIGINT NOT NULL DEFAULT 0,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE(task_id,question_id)
);
CREATE INDEX IF NOT EXISTS idx_group_probe_private_history
 ON group_model_probe_private_results(user_id,key_id,group_id,created_at DESC,id DESC);
INSERT INTO group_model_probe_private_results(user_id,key_id,task_id,group_id,model,question_id,text,tokens,elapsed_ms,created_at)
 SELECT t.user_id,t.key_id,t.task_id,(t.payload->>'group_id')::bigint,
 t.payload->>'model',item->>'question_id',item->'result'->>'text',
 (item->'result'->>'tokens')::bigint,COALESCE((item->'result'->>'elapsed_ms')::bigint,0),
 COALESCE((item->'result'->>'created_at')::timestamptz,t.updated_at)
 FROM group_model_probe_tasks t CROSS JOIN LATERAL jsonb_array_elements(t.payload->'items') item
 WHERE item->>'status'='success' AND item->'result'->>'text' IS NOT NULL
 ON CONFLICT(task_id,question_id) DO NOTHING;
