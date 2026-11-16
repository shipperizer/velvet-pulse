package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound indicates the requested resource does not exist or is not visible to the caller.
	ErrNotFound = errors.New("not found")
	// ErrForbidden indicates the caller is not a member of the target project.
	ErrForbidden = errors.New("forbidden")
	// ErrQuotaExceeded indicates the project reached its concurrent running sandbox limit.
	ErrQuotaExceeded = errors.New("quota exceeded")
	// ErrInvalidInput indicates a malformed or invalid domain input.
	ErrInvalidInput = errors.New("invalid input")
)

// SandboxStatus represents the lifecycle state of a sandbox.
type SandboxStatus string

const (
	SandboxStatusRunning SandboxStatus = "running"
	SandboxStatusStopped SandboxStatus = "stopped"
)

// PlanMaxRunningSandboxes returns the concurrent running sandbox limit for a project plan,
// consulting overrides first and falling back to built-in defaults (pro=50, free/other=5).
func PlanMaxRunningSandboxes(plan string, overrides map[string]int32) int32 {
	if overrides != nil {
		if limit, ok := overrides[plan]; ok && limit > 0 {
			return limit
		}
	}
	switch plan {
	case "pro":
		return 50
	default:
		return 5
	}
}

// User represents an authenticated platform user mapped from a JWT subject.
type User struct {
	ID        uuid.UUID
	Sub       string
	CreatedAt time.Time
}

// Project represents a multi-tenant project workspace.
type Project struct {
	ID        uuid.UUID
	Name      string
	Plan      string
	CreatedAt time.Time
}

// Plan defines quota and rate-limit tiers for projects.
type Plan struct {
	Name                   string
	MaxRunningSandboxes    int32
	ProjectRateLimitPerMin int64
	UserRateLimitPerMin    int64
	CreatedAt              time.Time
}

// Sandbox represents a sandbox instance inside a project.
type Sandbox struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
	CreatedBy uuid.UUID
	Status    SandboxStatus
	CreatedAt time.Time
	StoppedAt *time.Time
}
