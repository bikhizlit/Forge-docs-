ALTER TABLE analysis_jobs
    ADD COLUMN IF NOT EXISTS template_id TEXT REFERENCES templates(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_analysis_jobs_created_at ON analysis_jobs(created_at DESC);
