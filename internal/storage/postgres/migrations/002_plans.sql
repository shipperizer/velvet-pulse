CREATE TABLE IF NOT EXISTS plans (
    name TEXT PRIMARY KEY,
    max_running_sandboxes INTEGER NOT NULL CHECK (max_running_sandboxes > 0),
    project_rate_limit_per_min BIGINT NOT NULL CHECK (project_rate_limit_per_min > 0),
    user_rate_limit_per_min BIGINT NOT NULL CHECK (user_rate_limit_per_min > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO plans (name, max_running_sandboxes, project_rate_limit_per_min, user_rate_limit_per_min)
VALUES
    ('free', 5, 300, 60),
    ('pro', 50, 10000, 10000)
ON CONFLICT (name) DO NOTHING;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'projects_plan_fkey'
    ) THEN
        ALTER TABLE projects
            ADD CONSTRAINT projects_plan_fkey
            FOREIGN KEY (plan) REFERENCES plans(name);
    END IF;
END
$$;
