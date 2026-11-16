package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/shipperizer/e2b/internal/domain"
	"github.com/shipperizer/e2b/internal/storage/postgres"
)

func TestRepositoryIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pgCtr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("e2b"),
		tcpostgres.WithUsername("e2b"),
		tcpostgres.WithPassword("e2b"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if termErr := pgCtr.Terminate(context.Background()); termErr != nil {
			t.Logf("failed to terminate postgres container: %v", termErr)
		}
	})

	connStr, err := pgCtr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("failed to get postgres connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatalf("failed to create pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := postgres.RunMigrations(ctx, pool, 10*time.Second); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}

	repo := postgres.NewRepository(pool, 3*time.Second)

	// Upsert users
	u1, err := repo.UpsertUserBySub(ctx, "sub-user-1")
	if err != nil {
		t.Fatalf("UpsertUserBySub u1 failed: %v", err)
	}
	u1Again, err := repo.UpsertUserBySub(ctx, "sub-user-1")
	if err != nil || u1Again.ID != u1.ID {
		t.Fatalf("expected idempotent upsert for u1, got (%v, %v)", u1Again.ID, err)
	}
	u2, err := repo.UpsertUserBySub(ctx, "sub-user-2")
	if err != nil {
		t.Fatalf("UpsertUserBySub u2 failed: %v", err)
	}

	// Create project
	proj, err := repo.CreateProject(ctx, u1.ID, "alpha", "free")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// Non-member u2 cannot add member or create sandbox
	if err := repo.AddProjectMember(ctx, proj.ID, u2.ID, u2.ID, "member"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member AddProjectMember, got %v", err)
	}
	if _, err := repo.CreateSandboxWithinQuota(ctx, proj.ID, u2.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member CreateSandbox, got %v", err)
	}

	// Unknown target user returns ErrNotFound
	if err := repo.AddProjectMember(ctx, proj.ID, u1.ID, uuid.New(), "member"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing target user, got %v", err)
	}

	// Add u2 to project
	if err := repo.AddProjectMember(ctx, proj.ID, u1.ID, u2.ID, "member"); err != nil {
		t.Fatalf("AddProjectMember u2 failed: %v", err)
	}

	u2Projects, err := repo.ListProjectsByUser(ctx, u2.ID)
	if err != nil || len(u2Projects) != 1 || u2Projects[0].ID != proj.ID {
		t.Fatalf("expected u2 to list project %v, got %v (%v)", proj.ID, u2Projects, err)
	}

	// Free plan allows 5 running sandboxes; 6th returns ErrQuotaExceeded
	var firstSandbox domain.Sandbox
	for i := 0; i < 5; i++ {
		sb, err := repo.CreateSandboxWithinQuota(ctx, proj.ID, u2.ID)
		if err != nil {
			t.Fatalf("CreateSandboxWithinQuota %d failed: %v", i, err)
		}
		if i == 0 {
			firstSandbox = sb
		}
	}
	if _, err := repo.CreateSandboxWithinQuota(ctx, proj.ID, u1.ID); !errors.Is(err, domain.ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded on 6th sandbox, got %v", err)
	}

	// Stop one sandbox -> frees quota slot
	stopped, err := repo.StopSandbox(ctx, firstSandbox.ID, u1.ID)
	if err != nil || stopped.Status != domain.SandboxStatusStopped || stopped.StoppedAt == nil {
		t.Fatalf("StopSandbox failed: %+v (%v)", stopped, err)
	}
	if _, err := repo.CreateSandboxWithinQuota(ctx, proj.ID, u1.ID); err != nil {
		t.Fatalf("expected new sandbox after stop, got %v", err)
	}

	// List sandboxes with limit
	list, err := repo.ListSandboxesByProject(ctx, proj.ID, u2.ID, nil, 10)
	if err != nil || len(list) != 6 {
		t.Fatalf("expected 6 sandboxes, got %d (%v)", len(list), err)
	}
}
