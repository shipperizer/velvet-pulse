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

// RunMigrations applies embedded SQL schema migrations in lexical order.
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

	for _, name := range files {
		raw, err := fs.ReadFile(migrationsFS, "migrations/"+name)
		if err != nil {
			return fmt.Errorf("failed to read migration %s: %v", name, err)
		}
		if _, err := tx.Exec(opCtx, string(raw)); err != nil {
			return fmt.Errorf("failed to execute migration %s: %v", name, err)
		}
	}

	if err := tx.Commit(opCtx); err != nil {
		return fmt.Errorf("failed to commit migrations: %v", err)
	}
	return nil
}
