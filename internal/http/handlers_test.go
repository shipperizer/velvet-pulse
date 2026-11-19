package http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type fakeProjectRepo struct {
	createFn func(ctx context.Context, ownerID uuid.UUID, name, plan string) (domain.Project, error)
	listFn   func(ctx context.Context, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Project, error)
	addFn    func(ctx context.Context, projectID, actorID, targetID uuid.UUID, role string) error
}

func (f *fakeProjectRepo) CreateProject(ctx context.Context, ownerID uuid.UUID, name, plan string) (domain.Project, error) {
	return f.createFn(ctx, ownerID, name, plan)
}

func (f *fakeProjectRepo) ListProjectsByUser(ctx context.Context, userID uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Project, error) {
	return f.listFn(ctx, userID, cursor, limit)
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
	discardLog := zap.NewNop()
	userID := uuid.New()
	projID := uuid.New()
	sbID := uuid.New()
	now := time.Now().UTC()

	projRepo := &fakeProjectRepo{
		createFn: func(_ context.Context, _ uuid.UUID, name, plan string) (domain.Project, error) {
			return domain.Project{ID: projID, Name: name, Plan: plan, CreatedAt: now}, nil
		},
		listFn: func(_ context.Context, _ uuid.UUID, _ *uuid.UUID, _ int32) ([]domain.Project, error) {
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

func TestListPaginationHandlers(t *testing.T) {
	discardLog := zap.NewNop()
	userID := uuid.New()
	projID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)

	p1 := domain.Project{ID: uuid.New(), Name: "p1", Plan: "free", CreatedAt: now}
	p2 := domain.Project{ID: uuid.New(), Name: "p2", Plan: "free", CreatedAt: now.Add(-time.Second)}
	p3 := domain.Project{ID: uuid.New(), Name: "p3", Plan: "free", CreatedAt: now.Add(-2 * time.Second)}

	var capturedProjLimit int32
	var capturedProjCursor *uuid.UUID
	projRepo := &fakeProjectRepo{
		listFn: func(_ context.Context, _ uuid.UUID, cursor *uuid.UUID, limit int32) ([]domain.Project, error) {
			capturedProjLimit = limit
			capturedProjCursor = cursor
			if cursor == nil {
				return []domain.Project{p1, p2, p3}, nil
			}
			return []domain.Project{p3}, nil
		},
	}

	s1 := domain.Sandbox{ID: uuid.New(), ProjectID: projID, CreatedBy: userID, Status: domain.SandboxStatusRunning, CreatedAt: now}
	s2 := domain.Sandbox{ID: uuid.New(), ProjectID: projID, CreatedBy: userID, Status: domain.SandboxStatusRunning, CreatedAt: now.Add(-time.Second)}
	s3 := domain.Sandbox{ID: uuid.New(), ProjectID: projID, CreatedBy: userID, Status: domain.SandboxStatusRunning, CreatedAt: now.Add(-2 * time.Second)}

	var capturedSbLimit int32
	var sbReturnCount int
	sbRepo := &fakeSandboxRepo{
		listFn: func(_ context.Context, _, _ uuid.UUID, _ *uuid.UUID, limit int32) ([]domain.Sandbox, error) {
			capturedSbLimit = limit
			if sbReturnCount == 2 {
				return []domain.Sandbox{s1, s2}, nil
			}
			return []domain.Sandbox{s1, s2, s3}, nil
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

	// 1. Projects page 1 with limit=2 and 3 items returned (limit+1 lookahead) -> next_cursor present
	req := httptest.NewRequest(http.MethodGet, "/v1/projects?limit=2", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("projects page 1 status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if capturedProjLimit != 3 {
		t.Fatalf("expected repo limit 3 (limit+1), got %d", capturedProjLimit)
	}
	var projResp1 struct {
		Projects   []projectDTO `json:"projects"`
		NextCursor string       `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &projResp1); err != nil {
		t.Fatalf("unmarshal projects page 1 failed: %v", err)
	}
	if len(projResp1.Projects) != 2 || projResp1.NextCursor != p2.ID.String() {
		t.Fatalf("expected 2 projects and next_cursor=%s, got %+v", p2.ID, projResp1)
	}

	// 2. Projects page 2 using returned cursor -> parses UUID and omits next_cursor
	req2 := httptest.NewRequest(http.MethodGet, "/v1/projects?limit=2&cursor="+projResp1.NextCursor, nil)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("projects page 2 status = %d, want 200 (%s)", rec2.Code, rec2.Body.String())
	}
	if capturedProjCursor == nil || *capturedProjCursor != p2.ID {
		t.Fatalf("decoded cursor = %v, want %v", capturedProjCursor, p2.ID)
	}
	var projResp2 struct {
		Projects   []projectDTO `json:"projects"`
		NextCursor string       `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &projResp2); err != nil {
		t.Fatalf("unmarshal projects page 2 failed: %v", err)
	}
	if len(projResp2.Projects) != 1 || projResp2.NextCursor != "" {
		t.Fatalf("expected 1 project and empty next_cursor, got %+v", projResp2)
	}

	// 3. Invalid project cursor / limit -> 400
	for _, badPath := range []string{
		"/v1/projects?cursor=!!!",
		"/v1/projects?limit=0",
		"/v1/projects?limit=101",
		"/v1/projects?limit=abc",
	} {
		badReq := httptest.NewRequest(http.MethodGet, badPath, nil)
		badRec := httptest.NewRecorder()
		router.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", badPath, badRec.Code)
		}
	}

	// 4. Sandboxes exact fit (2 items when limit=2) -> omits next_cursor via limit+1 lookahead
	sbReturnCount = 2
	sbReqExact := httptest.NewRequest(http.MethodGet, "/v1/projects/"+projID.String()+"/sandboxes?limit=2", nil)
	sbRecExact := httptest.NewRecorder()
	router.ServeHTTP(sbRecExact, sbReqExact)
	if sbRecExact.Code != http.StatusOK || capturedSbLimit != 3 {
		t.Fatalf("sandboxes exact status=%d limit=%d", sbRecExact.Code, capturedSbLimit)
	}
	var sbRespExact struct {
		Sandboxes  []sandboxDTO `json:"sandboxes"`
		NextCursor string       `json:"next_cursor"`
	}
	if err := json.Unmarshal(sbRecExact.Body.Bytes(), &sbRespExact); err != nil {
		t.Fatalf("unmarshal sandboxes exact failed: %v", err)
	}
	if len(sbRespExact.Sandboxes) != 2 || sbRespExact.NextCursor != "" {
		t.Fatalf("expected 2 sandboxes and empty next_cursor, got %+v", sbRespExact)
	}

	// 5. Sandboxes with 3 items when limit=2 -> emits next_cursor for 2nd sandbox
	sbReturnCount = 3
	sbReqMore := httptest.NewRequest(http.MethodGet, "/v1/projects/"+projID.String()+"/sandboxes?limit=2", nil)
	sbRecMore := httptest.NewRecorder()
	router.ServeHTTP(sbRecMore, sbReqMore)
	if sbRecMore.Code != http.StatusOK {
		t.Fatalf("sandboxes more status = %d, want 200", sbRecMore.Code)
	}
	var sbRespMore struct {
		Sandboxes  []sandboxDTO `json:"sandboxes"`
		NextCursor string       `json:"next_cursor"`
	}
	if err := json.Unmarshal(sbRecMore.Body.Bytes(), &sbRespMore); err != nil {
		t.Fatalf("unmarshal sandboxes more failed: %v", err)
	}
	if len(sbRespMore.Sandboxes) != 2 || sbRespMore.NextCursor != s2.ID.String() {
		t.Fatalf("expected 2 sandboxes and next_cursor=%s, got %+v", s2.ID, sbRespMore)
	}
}
