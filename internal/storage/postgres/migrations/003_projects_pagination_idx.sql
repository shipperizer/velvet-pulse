DROP INDEX IF EXISTS idx_projects_created_at_id;
CREATE INDEX IF NOT EXISTS idx_projects_id_desc ON projects (id DESC);
