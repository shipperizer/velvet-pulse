package auth

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type userIDContextKey struct{}

// ContextWithUserID returns a copy of ctx carrying the internal user UUID.
func ContextWithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDContextKey{}, userID)
}

// UserIDFromContext extracts the internal user UUID from ctx.
func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDContextKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// UserProvisioner resolves or creates a user by JWT subject claim.
type UserProvisioner interface {
	UpsertUserBySub(ctx context.Context, sub string) (domain.User, error)
}

// ProvisionUser upserts the user by JWT sub claim and injects the internal user UUID into context.
func ProvisionUser(users UserProvisioner, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sub, ok := SubjectFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			user, err := users.UpsertUserBySub(r.Context(), sub)
			if err != nil {
				if log != nil {
					log.Error("failed to provision user", zap.Error(err))
				}
				writeJSONError(w, http.StatusInternalServerError, "failed to resolve user")
				return
			}

			next.ServeHTTP(w, r.WithContext(ContextWithUserID(r.Context(), user.ID)))
		})
	}
}

// RequireProjectMember verifies that the authenticated user belongs to project {id}.
func RequireProjectMember(cache domain.MembershipCache, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := UserIDFromContext(r.Context())
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			projectID, err := uuid.Parse(chi.URLParam(r, "id"))
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid project id")
				return
			}

			isMember, err := cache.IsMember(r.Context(), projectID, userID)
			if err != nil {
				if log != nil {
					log.Error("failed to check project membership", zap.Error(err))
				}
				writeJSONError(w, http.StatusInternalServerError, "failed to verify membership")
				return
			}
			if !isMember {
				writeJSONError(w, http.StatusForbidden, "forbidden")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
