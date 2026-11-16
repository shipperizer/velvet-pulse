package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shipperizer/e2b/internal/domain"
	"github.com/shipperizer/e2b/internal/storage/postgres/sqlcdb"
)

// Repository implements domain repositories backed by PostgreSQL and sqlc.
type Repository struct {
	pool       *pgxpool.Pool
	queries    *sqlcdb.Queries
	timeout    time.Duration
	planQuotas map[string]int32
}

// NewRepository creates a PostgreSQL Repository with a per-query timeout and optional plan quotas.
func NewRepository(pool *pgxpool.Pool, timeout time.Duration, planQuotas ...map[string]int32) *Repository {
	var quotas map[string]int32
	if len(planQuotas) > 0 {
		quotas = planQuotas[0]
	}
	return &Repository{
		pool:       pool,
		queries:    sqlcdb.New(pool),
		timeout:    timeout,
		planQuotas: quotas,
	}
}

// UpsertUserBySub inserts or returns the existing user for sub.
func (r *Repository) UpsertUserBySub(ctx context.Context, sub string) (domain.User, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	row, err := r.queries.UpsertUserBySub(opCtx, sub)
	if err != nil {
		return domain.User{}, fmt.Errorf("failed to upsert user: %v", err)
	}
	return domain.User{
		ID:        row.ID,
		Sub:       row.Sub,
		CreatedAt: row.CreatedAt,
	}, nil
}

// ListUsers returns all users ordered by creation time.
func (r *Repository) ListUsers(ctx context.Context) ([]domain.User, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := r.queries.ListUsers(opCtx)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %v", err)
	}

	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.User{
			ID:        row.ID,
			Sub:       row.Sub,
			CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

// DeleteUser removes the user with id or returns domain.ErrNotFound.
func (r *Repository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := r.queries.DeleteUser(opCtx, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %v", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// CreateProject creates a project and adds ownerID as its owner inside a transaction.
func (r *Repository) CreateProject(ctx context.Context, ownerID uuid.UUID, name, plan string) (domain.Project, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	tx, err := r.pool.Begin(opCtx)
	if err != nil {
		return domain.Project{}, fmt.Errorf("failed to begin project transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(opCtx) }()

	qtx := r.queries.WithTx(tx)
	proj, err := qtx.CreateProject(opCtx, sqlcdb.CreateProjectParams{
		Name: name,
		Plan: plan,
	})
	if err != nil {
		return domain.Project{}, fmt.Errorf("failed to create project: %v", err)
	}

	if err := qtx.InsertProjectMember(opCtx, sqlcdb.InsertProjectMemberParams{
		ProjectID: proj.ID,
		UserID:    ownerID,
		Role:      "owner",
	}); err != nil {
		return domain.Project{}, fmt.Errorf("failed to add project owner: %v", err)
	}

	if err := tx.Commit(opCtx); err != nil {
		return domain.Project{}, fmt.Errorf("failed to commit project creation: %v", err)
	}

	return domain.Project{
		ID:        proj.ID,
		Name:      proj.Name,
		Plan:      proj.Plan,
		CreatedAt: proj.CreatedAt,
	}, nil
}

// ListProjectsByUser returns all projects where userID is a member.
func (r *Repository) ListProjectsByUser(ctx context.Context, userID uuid.UUID) ([]domain.Project, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := r.queries.ListProjectsByUser(opCtx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list projects: %v", err)
	}

	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Project{
			ID:        row.ID,
			Name:      row.Name,
			Plan:      row.Plan,
			CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

// AddProjectMember adds targetUserID to projectID if actorUserID is a member and targetUserID exists.
func (r *Repository) AddProjectMember(ctx context.Context, projectID, actorUserID, targetUserID uuid.UUID, role string) error {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	isMember, err := r.queries.IsProjectMember(opCtx, sqlcdb.IsProjectMemberParams{
		ProjectID: projectID,
		UserID:    actorUserID,
	})
	if err != nil {
		return fmt.Errorf("failed to verify project membership: %v", err)
	}
	if !isMember {
		return domain.ErrForbidden
	}

	exists, err := r.queries.UserExists(opCtx, targetUserID)
	if err != nil {
		return fmt.Errorf("failed to verify target user: %v", err)
	}
	if !exists {
		return domain.ErrNotFound
	}

	if err := r.queries.InsertProjectMember(opCtx, sqlcdb.InsertProjectMemberParams{
		ProjectID: projectID,
		UserID:    targetUserID,
		Role:      role,
	}); err != nil {
		return fmt.Errorf("failed to insert project member: %v", err)
	}
	return nil
}

// ListProjectMemberIDs returns all user UUIDs belonging to projectID.
func (r *Repository) ListProjectMemberIDs(ctx context.Context, projectID uuid.UUID) ([]uuid.UUID, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	ids, err := r.queries.ListProjectMemberIDs(opCtx, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list project member ids: %v", err)
	}
	return ids, nil
}

// CreateSandboxWithinQuota atomically verifies membership and plan quota before inserting a running sandbox.
func (r *Repository) CreateSandboxWithinQuota(ctx context.Context, projectID, userID uuid.UUID) (domain.Sandbox, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	tx, err := r.pool.Begin(opCtx)
	if err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to begin sandbox transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(opCtx) }()

	qtx := r.queries.WithTx(tx)
	plan, err := qtx.GetProjectPlanForUpdate(opCtx, sqlcdb.GetProjectPlanForUpdateParams{
		ID:     projectID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sandbox{}, domain.ErrForbidden
	}
	if err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to lock project for sandbox quota: %v", err)
	}

	runningCount, err := qtx.CountRunningSandboxes(opCtx, projectID)
	if err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to count running sandboxes: %v", err)
	}

	maxRunning := int64(domain.PlanMaxRunningSandboxes(plan, r.planQuotas))
	if runningCount >= maxRunning {
		return domain.Sandbox{}, domain.ErrQuotaExceeded
	}

	row, err := qtx.InsertSandbox(opCtx, sqlcdb.InsertSandboxParams{
		ProjectID: projectID,
		CreatedBy: userID,
	})
	if err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to insert sandbox: %v", err)
	}

	if err := tx.Commit(opCtx); err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to commit sandbox creation: %v", err)
	}

	return mapSandbox(row), nil
}

// ListSandboxesByProject returns sandboxes for projectID scoped by userID membership.
func (r *Repository) ListSandboxesByProject(ctx context.Context, projectID, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Sandbox, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	isMember, err := r.queries.IsProjectMember(opCtx, sqlcdb.IsProjectMemberParams{
		ProjectID: projectID,
		UserID:    userID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to verify project membership: %v", err)
	}
	if !isMember {
		return nil, domain.ErrForbidden
	}

	var pgCursor pgtype.UUID
	if cursor != nil {
		pgCursor = pgtype.UUID{Bytes: *cursor, Valid: true}
	}

	rows, err := r.queries.ListSandboxesByProject(opCtx, sqlcdb.ListSandboxesByProjectParams{
		ProjectID: projectID,
		UserID:    userID,
		Limit:     limit,
		CursorID:  pgCursor,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list sandboxes: %v", err)
	}

	out := make([]domain.Sandbox, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapSandbox(row))
	}
	return out, nil
}

// StopSandbox marks a sandbox stopped if userID is a member of its owning project.
func (r *Repository) StopSandbox(ctx context.Context, sandboxID, userID uuid.UUID) (domain.Sandbox, error) {
	opCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	row, err := r.queries.StopSandbox(opCtx, sqlcdb.StopSandboxParams{
		ID:     sandboxID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sandbox{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Sandbox{}, fmt.Errorf("failed to stop sandbox: %v", err)
	}
	return mapSandbox(row), nil
}

func mapSandbox(row sqlcdb.Sandbox) domain.Sandbox {
	var stoppedAt *time.Time
	if row.StoppedAt.Valid {
		t := row.StoppedAt.Time
		stoppedAt = &t
	}
	return domain.Sandbox{
		ID:        row.ID,
		ProjectID: row.ProjectID,
		CreatedBy: row.CreatedBy,
		Status:    domain.SandboxStatus(row.Status),
		CreatedAt: row.CreatedAt,
		StoppedAt: stoppedAt,
	}
}
