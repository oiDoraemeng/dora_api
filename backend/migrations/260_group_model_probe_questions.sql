-- Separate histories by the actual question/version. The old candy prompt was
-- a different problem; never relabel those answers as the corrected candy test.
ALTER TABLE group_model_probe_results
    ADD COLUMN IF NOT EXISTS question_id VARCHAR(64) NOT NULL DEFAULT 'candy-legacy-v0';
UPDATE group_model_probe_results SET question_id = 'pelican-v1'
    WHERE mode = 'pelican' AND question_id = 'candy-legacy-v0';
ALTER TABLE group_model_probe_results ALTER COLUMN question_id DROP DEFAULT;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'group_model_probe_results'::regclass
        AND conname = 'group_model_probe_question_mode') THEN
        ALTER TABLE group_model_probe_results ADD CONSTRAINT group_model_probe_question_mode CHECK (
            (mode = 'candy' AND question_id IN ('candy-legacy-v0', 'candy-shapes-v1')) OR
            (mode = 'pelican' AND question_id = 'pelican-v1')
        );
    END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_group_model_probe_question_lookup
    ON group_model_probe_results (group_id, question_id, created_at DESC, id DESC);
