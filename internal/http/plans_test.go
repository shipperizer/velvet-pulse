package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

type fakePlanRepoHTTP struct {
	plans []domain.Plan
	err   error
}

func (f *fakePlanRepoHTTP) UpsertPlan(_ context.Context, plan domain.Plan) (domain.Plan, error) {
	return plan, f.err
}

func (f *fakePlanRepoHTTP) ListPlans(_ context.Context) ([]domain.Plan, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.plans, nil
}

func (f *fakePlanRepoHTTP) GetProjectPlan(_ context.Context, _ uuid.UUID) (domain.Plan, error) {
	if len(f.plans) == 0 {
		return domain.Plan{}, domain.ErrNotFound
	}
	return f.plans[0], f.err
}

type fakePlanProjectRepo struct {
	project domain.Project
	plan    domain.Plan
	err     error
}

func (f *fakePlanProjectRepo) CreateProject(_ context.Context, _ uuid.UUID, name, plan string) (domain.Project, error) {
	return domain.Project{ID: uuid.New(), Name: name, Plan: plan}, f.err
}

func (f *fakePlanProjectRepo) ListProjectsByUser(_ context.Context, _ uuid.UUID) ([]domain.Project, error) {
	return nil, f.err
}

func (f *fakePlanProjectRepo) AddProjectMember(_ context.Context, _, _, _ uuid.UUID, _ string) error {
	return f.err
}

func (f *fakePlanProjectRepo) ListProjectMemberIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return nil, f.err
}

func (f *fakePlanProjectRepo) UpdateProjectPlan(_ context.Context, projectID, _ uuid.UUID, planName string) (domain.Project, domain.Plan, error) {
	if f.err != nil {
		return domain.Project{}, domain.Plan{}, f.err
	}
	p := f.project
	p.ID = projectID
	p.Plan = planName
	return p, f.plan, nil
}

type fakeHTTPPlanCache struct {
	setCalled bool
	lastPlan  domain.Plan
}

func (f *fakeHTTPPlanCache) GetProjectPlan(_ context.Context, _ uuid.UUID) (domain.Plan, error) {
	return f.lastPlan, nil
}

func (f *fakeHTTPPlanCache) SetProjectPlan(_ context.Context, _ uuid.UUID, plan domain.Plan) error {
	f.setCalled = true
	f.lastPlan = plan
	return nil
}

func TestPlanListEndpoint(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := &fakePlanRepoHTTP{
		plans: []domain.Plan{
			{Name: "free", MaxRunningSandboxes: 5, ProjectRateLimitPerMin: 300, UserRateLimitPerMin: 60},
			{Name: "pro", MaxRunningSandboxes: 50, ProjectRateLimitPerMin: 10000, UserRateLimitPerMin: 10000},
		},
	}

	router := NewRouter(RouterDeps{
		Logger: discardLog,
		V1: &V1Routes{
			Plans: NewPlanHandler(repo, discardLog),
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/plans", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/plans status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	var body struct {
		Plans []planDTO `json:"plans"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(body.Plans) != 2 {
		t.Fatalf("got %d plans, want 2", len(body.Plans))
	}
	if body.Plans[1].Name != "pro" || body.Plans[1].ProjectRateLimitPerMin != 10000 || body.Plans[1].UserRateLimitPerMin != 10000 {
		t.Fatalf("unexpected pro plan: %+v", body.Plans[1])
	}
}

func TestUpdateProjectPlanEndpoint(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	actorID := uuid.New()
	projID := uuid.New()

	tests := []struct {
		name      string
		pathID    string
		body      string
		repoErr   error
		wantCode  int
		wantCache bool
	}{
		{
			name:      "owner upgrades project to pro",
			pathID:    projID.String(),
			body:      `{"plan":"pro"}`,
			wantCode:  http.StatusOK,
			wantCache: true,
		},
		{
			name:     "non-owner gets 403",
			pathID:   projID.String(),
			body:     `{"plan":"pro"}`,
			repoErr:  domain.ErrForbidden,
			wantCode: http.StatusForbidden,
		},
		{
			name:     "missing project gets 404",
			pathID:   projID.String(),
			body:     `{"plan":"pro"}`,
			repoErr:  domain.ErrNotFound,
			wantCode: http.StatusNotFound,
		},
		{
			name:     "unknown plan gets 400",
			pathID:   projID.String(),
			body:     `{"plan":"nonexistent"}`,
			repoErr:  domain.ErrInvalidInput,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "empty plan gets 400",
			pathID:   projID.String(),
			body:     `{"plan":"  "}`,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "invalid project uuid gets 400",
			pathID:   "not-a-uuid",
			body:     `{"plan":"pro"}`,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "unexpected repo error gets 500",
			pathID:   projID.String(),
			body:     `{"plan":"pro"}`,
			repoErr:  errors.New("db down"),
			wantCode: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakePlanProjectRepo{
				project: domain.Project{ID: projID, Name: "my-proj", CreatedAt: time.Now().UTC()},
				plan:    domain.Plan{Name: "pro", MaxRunningSandboxes: 50, ProjectRateLimitPerMin: 10000, UserRateLimitPerMin: 10000},
				err:     tc.repoErr,
			}
			cache := &fakeHTTPPlanCache{}

			router := NewRouter(RouterDeps{
				Logger: discardLog,
				V1: &V1Routes{
					ProvisionUser: func(next http.Handler) http.Handler {
						return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							next.ServeHTTP(w, r.WithContext(auth.ContextWithUserID(r.Context(), actorID)))
						})
					},
					Projects: NewProjectHandler(repo, nil, discardLog, cache),
				},
			})

			req := httptest.NewRequest(http.MethodPatch, "/v1/projects/"+tc.pathID+"/plan", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if cache.setCalled != tc.wantCache {
				t.Fatalf("cache.setCalled = %v, want %v", cache.setCalled, tc.wantCache)
			}
		})
	}
}
