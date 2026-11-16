package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/shipperizer/e2b/internal/config"
	"github.com/shipperizer/e2b/internal/domain"
	"github.com/shipperizer/e2b/internal/storage/postgres"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cmd := newRootCmd(os.Stdout, os.Stderr, os.Getenv, openPostgresUserRepo(os.Getenv))
	if err := cmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func newRootCmd(out, errOut io.Writer, getenv func(string) string, openRepo userRepoOpener) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "e2b-cli",
		Short:         "Manage users and development tokens for the E2B API",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetOut(out)
	cmd.SetErr(errOut)

	cmd.AddCommand(
		newUserCmd(openRepo),
		newTokenCmd(getenv),
	)
	return cmd
}

func openPostgresUserRepo(getenv func(string) string) userRepoOpener {
	return func(ctx context.Context) (domain.UserRepository, func(), error) {
		cfg, err := config.Load(getenv)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to load configuration: %v", err)
		}

		dbCtx, cancel := context.WithTimeout(ctx, cfg.DBTimeout)
		defer cancel()

		pool, err := pgxpool.New(dbCtx, cfg.DatabaseURL)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create postgres pool: %v", err)
		}
		if err := pool.Ping(dbCtx); err != nil {
			pool.Close()
			return nil, nil, fmt.Errorf("failed to connect to postgres: %v", err)
		}

		repo := postgres.NewRepository(pool, cfg.DBTimeout)
		return repo, pool.Close, nil
	}
}
