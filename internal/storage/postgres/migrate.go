package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

const migrationAdvisoryLockID int64 = 72839401

// RunMigrations applies unapplied embedded SQL schema migrations under a PostgreSQL advisory lock.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) error {
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("failed to read migrations directory: %v", err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)

	tx, err := pool.Begin(opCtx)
	if err != nil {
		return fmt.Errorf("failed to begin migration transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(opCtx) }()

	if _, err := tx.Exec(opCtx, `SELECT pg_advisory_xact_lock($1)`, migrationAdvisoryLockID); err != nil {
		return fmt.Errorf("failed to acquire migration lock: %v", err)
	}

	if _, err := tx.Exec(opCtx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`); err != nil {
		return fmt.Errorf("failed to ensure schema_migrations table: %v", err)
	}

	for _, name := range files {
		var applied bool
		if err := tx.QueryRow(opCtx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&applied); err != nil {
			return fmt.Errorf("failed to check migration %s: %v", name, err)
		}
		if applied {
			continue
		}

		raw, err := fs.ReadFile(migrationsFS, "migrations/"+name)
		if err != nil {
			return fmt.Errorf("failed to read migration %s: %v", name, err)
		}
		if _, err := tx.Exec(opCtx, string(raw)); err != nil {
			return fmt.Errorf("failed to execute migration %s: %v", name, err)
		}
		if _, err := tx.Exec(opCtx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			return fmt.Errorf("failed to record migration %s: %v", name, err)
		}
	}

	if err := tx.Commit(opCtx); err != nil {
		return fmt.Errorf("failed to commit migrations: %v", err)
	}
	return nil
}
