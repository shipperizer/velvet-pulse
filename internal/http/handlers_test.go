package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shipperizer/e2b/internal/auth"
	"github.com/shipperizer/e2b/internal/domain"
)

type fakeProjectRepo struct {
	createFn func(ctx context.Context, ownerID uuid.UUID, name, plan string) (domain.Project, error)
	listFn   func(ctx context.Context, userID uuid.UUID) ([]domain.Project, error)
	addFn    func(ctx context.Context, projectID, actorID, targetID uuid.UUID, role string) error
}

func (f *fakeProjectRepo) CreateProject(ctx context.Context, ownerID uuid.UUID, name, plan string) (domain.Project, error) {
	return f.createFn(ctx, ownerID, name, plan)
}

func (f *fakeProjectRepo) ListProjectsByUser(ctx context.Context, userID uuid.UUID) ([]domain.Project, error) {
	return f.listFn(ctx, userID)
}

func (f *fakeProjectRepo) AddProjectMember(ctx context.Context, projectID, actorID, targetID uuid.UUID, role string) error {
	return f.addFn(ctx, projectID, actorID, targetID, role)
}

func (f *fakeProjectRepo) ListProjectMemberIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

func (f *fakeProjectRepo) UpdateProjectPlan(_ context.Context, _, _ uuid.UUID, _ string) (domain.Project, domain.Plan, error) {
	return domain.Project{}, domain.Plan{}, nil
}

type fakeSandboxRepo struct {
	createFn func(ctx context.Context, projectID, userID uuid.UUID) (domain.Sandbox, error)
	listFn   func(ctx context.Context, projectID, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Sandbox, error)
	stopFn   func(ctx context.Context, sandboxID, userID uuid.UUID) (domain.Sandbox, error)
}

func (f *fakeSandboxRepo) CreateSandboxWithinQuota(ctx context.Context, projectID, userID uuid.UUID) (domain.Sandbox, error) {
	return f.createFn(ctx, projectID, userID)
}

func (f *fakeSandboxRepo) ListSandboxesByProject(ctx context.Context, projectID, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Sandbox, error) {
	return f.listFn(ctx, projectID, userID, cursor, limit)
}

func (f *fakeSandboxRepo) StopSandbox(ctx context.Context, sandboxID, userID uuid.UUID) (domain.Sandbox, error) {
	return f.stopFn(ctx, sandboxID, userID)
}

type fakeCache struct{}

func (fakeCache) IsMember(_ context.Context, _, _ uuid.UUID) (bool, error) { return true, nil }
func (fakeCache) AddMember(_ context.Context, _, _ uuid.UUID) error         { return nil }

func TestProjectAndSandboxHandlers(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	userID := uuid.New()
	projID := uuid.New()
	sbID := uuid.New()
	now := time.Now().UTC()

	projRepo := &fakeProjectRepo{
		createFn: func(_ context.Context, _ uuid.UUID, name, plan string) (domain.Project, error) {
			return domain.Project{ID: projID, Name: name, Plan: plan, CreatedAt: now}, nil
		},
		listFn: func(_ context.Context, _ uuid.UUID) ([]domain.Project, error) {
			return []domain.Project{{ID: projID, Name: "demo", Plan: "free", CreatedAt: now}}, nil
		},
		addFn: func(_ context.Context, _, _, targetID uuid.UUID, _ string) error {
			if targetID == uuid.Nil {
				return domain.ErrNotFound
			}
			return nil
		},
	}

	sbRepo := &fakeSandboxRepo{
		createFn: func(_ context.Context, pID, uID uuid.UUID) (domain.Sandbox, error) {
			if pID == uuid.Nil {
				return domain.Sandbox{}, domain.ErrQuotaExceeded
			}
			return domain.Sandbox{ID: sbID, ProjectID: pID, CreatedBy: uID, Status: domain.SandboxStatusRunning, CreatedAt: now}, nil
		},
		listFn: func(_ context.Context, pID, uID uuid.UUID, _ *uuid.UUID, _ int32) ([]domain.Sandbox, error) {
			return []domain.Sandbox{{ID: sbID, ProjectID: pID, CreatedBy: uID, Status: domain.SandboxStatusRunning, CreatedAt: now}}, nil
		},
		stopFn: func(_ context.Context, sID, uID uuid.UUID) (domain.Sandbox, error) {
			if sID == uuid.Nil {
				return domain.Sandbox{}, domain.ErrNotFound
			}
			return domain.Sandbox{ID: sID, ProjectID: projID, CreatedBy: uID, Status: domain.SandboxStatusStopped, CreatedAt: now, StoppedAt: &now}, nil
		},
	}

	router := NewRouter(RouterDeps{
		Logger: discardLog,
		V1: &V1Routes{
			BearerAuth: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(auth.ContextWithUserID(r.Context(), userID)))
				})
			},
			Projects:  NewProjectHandler(projRepo, fakeCache{}, discardLog),
			Sandboxes: NewSandboxHandler(sbRepo, discardLog),
		},
	})

	tests := []struct {
		name     string
		method   string
		path     string
		body     any
		wantCode int
	}{
		{
			name:     "create project",
			method:   http.MethodPost,
			path:     "/v1/projects",
			body:     map[string]string{"name": "alpha"},
			wantCode: http.StatusCreated,
		},
		{
			name:     "create project empty name returns 400",
			method:   http.MethodPost,
			path:     "/v1/projects",
			body:     map[string]string{"name": "   "},
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "list projects",
			method:   http.MethodGet,
			path:     "/v1/projects",
			wantCode: http.StatusOK,
		},
		{
			name:     "add project member",
			method:   http.MethodPost,
			path:     "/v1/projects/" + projID.String() + "/members",
			body:     map[string]string{"user_id": uuid.New().String()},
			wantCode: http.StatusCreated,
		},
		{
			name:     "create sandbox",
			method:   http.MethodPost,
			path:     "/v1/projects/" + projID.String() + "/sandboxes",
			wantCode: http.StatusCreated,
		},
		{
			name:     "create sandbox quota exceeded returns 429",
			method:   http.MethodPost,
			path:     "/v1/projects/" + uuid.Nil.String() + "/sandboxes",
			wantCode: http.StatusTooManyRequests,
		},
		{
			name:     "list sandboxes",
			method:   http.MethodGet,
			path:     "/v1/projects/" + projID.String() + "/sandboxes",
			wantCode: http.StatusOK,
		},
		{
			name:     "stop sandbox",
			method:   http.MethodDelete,
			path:     "/v1/sandboxes/" + sbID.String(),
			wantCode: http.StatusOK,
		},
		{
			name:     "stop missing sandbox returns 404",
			method:   http.MethodDelete,
			path:     "/v1/sandboxes/" + uuid.Nil.String(),
			wantCode: http.StatusNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader io.Reader
			if tc.body != nil {
				raw, err := json.Marshal(tc.body)
				if err != nil {
					t.Fatalf("marshal body failed: %v", err)
				}
				bodyReader = bytes.NewReader(raw)
			}
			req := httptest.NewRequest(tc.method, tc.path, bodyReader)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantCode, rec.Body.String())
			}
		})
	}
}
