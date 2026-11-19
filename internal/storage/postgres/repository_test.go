package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/shipperizer/velvet-pulse/internal/domain"
	"github.com/shipperizer/velvet-pulse/internal/storage/postgres"
)

func TestRepositoryIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pgCtr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("sandbox"),
		tcpostgres.WithUsername("sandbox"),
		tcpostgres.WithPassword("sandbox"),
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

	u2Projects, err := repo.ListProjectsByUser(ctx, u2.ID, nil, 50)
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

	// List sandboxes with limit and cursor pagination
	list, err := repo.ListSandboxesByProject(ctx, proj.ID, u2.ID, nil, 10)
	if err != nil || len(list) != 6 {
		t.Fatalf("expected 6 sandboxes, got %d (%v)", len(list), err)
	}
	page2, err := repo.ListSandboxesByProject(ctx, proj.ID, u2.ID, &list[2].ID, 10)
	if err != nil || len(page2) != 3 {
		t.Fatalf("expected 3 sandboxes after cursor, got %d (%v)", len(page2), err)
	}
	if _, err := repo.ListSandboxesByProject(ctx, proj.ID, uuid.New(), nil, 10); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member ListSandboxesByProject, got %v", err)
	}
	if _, err := repo.StopSandbox(ctx, uuid.New(), u1.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing StopSandbox, got %v", err)
	}

	// Verify RunMigrations is idempotent (schema_migrations skips already-applied files)
	if err := postgres.RunMigrations(ctx, pool, 10*time.Second); err != nil {
		t.Fatalf("idempotent RunMigrations failed: %v", err)
	}

	// ListProjectMemberIDs
	memberIDs, err := repo.ListProjectMemberIDs(ctx, proj.ID)
	if err != nil || len(memberIDs) != 2 {
		t.Fatalf("expected 2 project member IDs, got %d (%v)", len(memberIDs), err)
	}

	// Plan management: ListPlans, UpsertPlan, GetProjectPlan, UpdateProjectPlan
	plans, err := repo.ListPlans(ctx)
	if err != nil || len(plans) < 2 {
		t.Fatalf("expected >= 2 seeded plans, got %d (%v)", len(plans), err)
	}
	if _, err := repo.UpsertPlan(ctx, domain.Plan{Name: "", MaxRunningSandboxes: 1}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid UpsertPlan, got %v", err)
	}
	customPlan, err := repo.UpsertPlan(ctx, domain.Plan{
		Name:                   "enterprise",
		MaxRunningSandboxes:    200,
		ProjectRateLimitPerMin: 20000,
		UserRateLimitPerMin:    20000,
	})
	if err != nil || customPlan.Name != "enterprise" {
		t.Fatalf("UpsertPlan enterprise failed: %+v (%v)", customPlan, err)
	}

	projPlan, err := repo.GetProjectPlan(ctx, proj.ID)
	if err != nil || projPlan.Name != "free" {
		t.Fatalf("GetProjectPlan = (%+v, %v), want free", projPlan, err)
	}
	if _, err := repo.GetProjectPlan(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing project plan, got %v", err)
	}

	if _, _, err := repo.UpdateProjectPlan(ctx, proj.ID, u1.ID, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty plan, got %v", err)
	}
	if _, _, err := repo.UpdateProjectPlan(ctx, uuid.New(), u1.ID, "pro"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing project, got %v", err)
	}
	if _, _, err := repo.UpdateProjectPlan(ctx, proj.ID, u2.ID, "pro"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner UpdateProjectPlan, got %v", err)
	}
	if _, _, err := repo.UpdateProjectPlan(ctx, proj.ID, u1.ID, "nonexistent"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for unknown plan, got %v", err)
	}
	updatedProj, updatedPlan, err := repo.UpdateProjectPlan(ctx, proj.ID, u1.ID, "pro")
	if err != nil || updatedProj.Plan != "pro" || updatedPlan.MaxRunningSandboxes != 50 {
		t.Fatalf("UpdateProjectPlan to pro failed: proj=%+v plan=%+v err=%v", updatedProj, updatedPlan, err)
	}

	// User management: ListUsers & DeleteUser
	u3, err := repo.UpsertUserBySub(ctx, "sub-user-3")
	if err != nil {
		t.Fatalf("UpsertUserBySub u3 failed: %v", err)
	}
	users, err := repo.ListUsers(ctx)
	if err != nil || len(users) != 3 {
		t.Fatalf("expected 3 users, got %d (%v)", len(users), err)
	}
	if err := repo.DeleteUser(ctx, u3.ID); err != nil {
		t.Fatalf("DeleteUser u3 failed: %v", err)
	}
	if err := repo.DeleteUser(ctx, u3.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting already-deleted user, got %v", err)
	}

	// Keyset pagination for ListProjectsByUser
	pUser, err := repo.UpsertUserBySub(ctx, "sub-pagination-user")
	if err != nil {
		t.Fatalf("UpsertUserBySub pagination user failed: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := repo.CreateProject(ctx, pUser.ID, "paginated-proj", "free"); err != nil {
			t.Fatalf("CreateProject %d failed: %v", i, err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Fetch limit+1 = 3 when limit=2: returns all 3, confirming more exist.
	projPage1, err := repo.ListProjectsByUser(ctx, pUser.ID, nil, 3)
	if err != nil || len(projPage1) != 3 {
		t.Fatalf("expected 3 projects on page 1 lookahead, got %d (%v)", len(projPage1), err)
	}
	// Verify UUIDv7 and descending id order
	if projPage1[0].ID.Version() != 7 || projPage1[0].ID.String() <= projPage1[1].ID.String() || projPage1[1].ID.String() <= projPage1[2].ID.String() {
		t.Fatalf("expected UUIDv7 projects ordered by id DESC: %+v", projPage1)
	}

	// Cursor after 2nd item should return only the 3rd (oldest) item.
	projPage2, err := repo.ListProjectsByUser(ctx, pUser.ID, &projPage1[1].ID, 3)
	if err != nil || len(projPage2) != 1 || projPage2[0].ID != projPage1[2].ID {
		t.Fatalf("expected remaining project %v on page 2, got %+v (%v)", projPage1[2].ID, projPage2, err)
	}
}
