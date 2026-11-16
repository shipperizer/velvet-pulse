package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/shipperizer/e2b/internal/domain"
)

type fakeUserRepo struct {
	user domain.User
	err  error
}

func (f *fakeUserRepo) UpsertUserBySub(_ context.Context, sub string) (domain.User, error) {
	if f.err != nil {
		return domain.User{}, f.err
	}
	u := f.user
	u.Sub = sub
	return u, nil
}

func (f *fakeUserRepo) ListUsers(_ context.Context) ([]domain.User, error) {
	return nil, f.err
}

func (f *fakeUserRepo) DeleteUser(_ context.Context, _ uuid.UUID) error {
	return f.err
}

type fakeMembershipCache struct {
	allow bool
	err   error
}

func (f *fakeMembershipCache) IsMember(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return f.allow, f.err
}

func (f *fakeMembershipCache) AddMember(_ context.Context, _, _ uuid.UUID) error {
	return nil
}

func TestProvisionUserMiddleware(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	uid := uuid.New()

	tests := []struct {
		name     string
		sub      string
		repoErr  error
		wantCode int
	}{
		{name: "provisions user and injects id", sub: "sub-1", wantCode: http.StatusOK},
		{name: "missing subject returns 401", sub: "", wantCode: http.StatusUnauthorized},
		{name: "repo error returns 500", sub: "sub-1", repoErr: errors.New("db down"), wantCode: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mw := ProvisionUser(&fakeUserRepo{user: domain.User{ID: uid}, err: tc.repoErr}, discardLog)
			handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotID, ok := UserIDFromContext(r.Context())
				if !ok || gotID != uid {
					t.Fatalf("UserIDFromContext = (%v, %v), want (%v, true)", gotID, ok, uid)
				}
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/v1/projects", nil)
			if tc.sub != "" {
				req = req.WithContext(ContextWithSubject(req.Context(), tc.sub))
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
		})
	}
}

func TestRequireProjectMemberMiddleware(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	uid := uuid.New()
	pid := uuid.New()

	tests := []struct {
		name     string
		projID   string
		allow    bool
		cacheErr error
		wantCode int
	}{
		{name: "member allowed", projID: pid.String(), allow: true, wantCode: http.StatusOK},
		{name: "non-member forbidden", projID: pid.String(), allow: false, wantCode: http.StatusForbidden},
		{name: "invalid uuid returns 400", projID: "not-a-uuid", allow: true, wantCode: http.StatusBadRequest},
		{name: "cache error returns 500", projID: pid.String(), cacheErr: errors.New("boom"), wantCode: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req.WithContext(ContextWithUserID(req.Context(), uid)))
				})
			})
			r.With(RequireProjectMember(&fakeMembershipCache{allow: tc.allow, err: tc.cacheErr}, discardLog)).
				Get("/v1/projects/{id}/sandboxes", func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				})

			req := httptest.NewRequest(http.MethodGet, "/v1/projects/"+tc.projID+"/sandboxes", nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
		})
	}
}
