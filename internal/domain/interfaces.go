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
	ListProjectsByUser(ctx context.Context, userID uuid.UUID) ([]Project, error)
	AddProjectMember(ctx context.Context, projectID, actorUserID, targetUserID uuid.UUID, role string) error
	ListProjectMemberIDs(ctx context.Context, projectID uuid.UUID) ([]uuid.UUID, error)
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
