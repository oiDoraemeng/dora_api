-- Allow one API key to be associated with several groups while preserving
-- group_id as the primary group for existing routing and billing behavior.
ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS group_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

UPDATE api_keys
SET group_ids = jsonb_build_array(group_id)
WHERE group_id IS NOT NULL
  AND (group_ids IS NULL OR jsonb_array_length(group_ids) = 0);

CREATE INDEX IF NOT EXISTS idx_api_keys_group_ids_gin
    ON api_keys USING GIN (group_ids);
