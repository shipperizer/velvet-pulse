package domain

import (
	"context"

	"github.com/google/uuid"
)

//go:generate mockgen -source=interfaces.go -destination=mock_domain_test.go -package=domain

// UserRepository manages user persistence.
type UserRepository interface {
	UpsertUserBySub(ctx context.Context, sub string) (User, error)
	ListUsers(ctx context.Context) ([]User, error)
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

// ProjectRepository manages projects and project memberships.
type ProjectRepository interface {
	CreateProject(ctx context.Context, ownerID uuid.UUID, name, plan string) (Project, error)
	ListProjectsByUser(ctx context.Context, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]Project, error)
	AddProjectMember(ctx context.Context, projectID, actorUserID, targetUserID uuid.UUID, role string) error
	ListProjectMemberIDs(ctx context.Context, projectID uuid.UUID) ([]uuid.UUID, error)
	UpdateProjectPlan(ctx context.Context, projectID, actorUserID uuid.UUID, planName string) (Project, Plan, error)
}

// PlanRepository manages plan tier definitions.
type PlanRepository interface {
	UpsertPlan(ctx context.Context, plan Plan) (Plan, error)
	ListPlans(ctx context.Context) ([]Plan, error)
	GetProjectPlan(ctx context.Context, projectID uuid.UUID) (Plan, error)
}

// PlanCache caches project plan limits for fast rate-limit checks.
type PlanCache interface {
	GetProjectPlan(ctx context.Context, projectID uuid.UUID) (Plan, error)
	SetProjectPlan(ctx context.Context, projectID uuid.UUID, plan Plan) error
}

// SandboxRepository manages sandboxes within projects.
type SandboxRepository interface {
	CreateSandboxWithinQuota(ctx context.Context, projectID, userID uuid.UUID) (Sandbox, error)
	ListSandboxesByProject(ctx context.Context, projectID, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]Sandbox, error)
	StopSandbox(ctx context.Context, sandboxID, userID uuid.UUID) (Sandbox, error)
}

// MembershipCache caches project member UUIDs for fast authorization checks.
type MembershipCache interface {
	IsMember(ctx context.Context, projectID, userID uuid.UUID) (bool, error)
	AddMember(ctx context.Context, projectID, userID uuid.UUID) error
}
