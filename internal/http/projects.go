package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	"github.com/shipperizer/velvet-pulse/internal/domain"
)

// ProjectHandler serves project and project-membership HTTP endpoints.
type ProjectHandler struct {
	repo      domain.ProjectRepository
	cache     domain.MembershipCache
	planCache domain.PlanCache
	log       *zap.Logger
}

// NewProjectHandler constructs a ProjectHandler.
func NewProjectHandler(repo domain.ProjectRepository, cache domain.MembershipCache, log *zap.Logger, planCache ...domain.PlanCache) *ProjectHandler {
	var pc domain.PlanCache
	if len(planCache) > 0 {
		pc = planCache[0]
	}
	return &ProjectHandler{
		repo:      repo,
		cache:     cache,
		planCache: pc,
		log:       log,
	}
}

type createProjectRequest struct {
	Name string `json:"name"`
}

type updateProjectPlanRequest struct {
	Plan string `json:"plan"`
}

type addMemberRequest struct {
	UserID string `json:"user_id"`
}

type projectDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Plan      string    `json:"plan"`
	CreatedAt time.Time `json:"created_at"`
}

// Create handles POST /v1/projects.
func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req createProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "project name is required")
		return
	}

	proj, err := h.repo.CreateProject(r.Context(), userID, name, "free")
	if err != nil {
		h.logError("failed to create project", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to create project")
		return
	}

	if h.cache != nil {
		if cacheErr := h.cache.AddMember(r.Context(), proj.ID, userID); cacheErr != nil && h.log != nil {
			h.log.Warn("failed to update membership cache on project create", zap.Error(cacheErr))
		}
	}

	writeJSON(w, http.StatusCreated, toProjectDTO(proj))
}

// List handles GET /v1/projects.
func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var cursor *uuid.UUID
	if rawCursor := r.URL.Query().Get("cursor"); rawCursor != "" {
		parsed, err := uuid.Parse(rawCursor)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		cursor = &parsed
	}

	limit := int32(50)
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 || parsed > 100 {
			writeJSONError(w, http.StatusBadRequest, "invalid limit: must be between 1 and 100")
			return
		}
		limit = int32(parsed)
	}

	projects, err := h.repo.ListProjectsByUser(r.Context(), userID, cursor, limit+1)
	if err != nil {
		h.logError("failed to list projects", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to list projects")
		return
	}

	var nextCursor string
	if len(projects) > int(limit) {
		projects = projects[:limit]
		nextCursor = projects[len(projects)-1].ID.String()
	}

	out := make([]projectDTO, 0, len(projects))
	for _, p := range projects {
		out = append(out, toProjectDTO(p))
	}

	resp := map[string]any{"projects": out}
	if nextCursor != "" {
		resp["next_cursor"] = nextCursor
	}
	writeJSON(w, http.StatusOK, resp)
}

// AddMember handles POST /v1/projects/{id}/members.
func (h *ProjectHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	actorID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	var req addMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	targetID, err := uuid.Parse(strings.TrimSpace(req.UserID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid user_id")
		return
	}

	if err := h.repo.AddProjectMember(r.Context(), projectID, actorID, targetID, "member"); err != nil {
		switch {
		case errors.Is(err, domain.ErrForbidden):
			writeJSONError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, domain.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "target user not found")
		default:
			h.logError("failed to add project member", err)
			writeJSONError(w, http.StatusInternalServerError, "failed to add project member")
		}
		return
	}

	if h.cache != nil {
		if cacheErr := h.cache.AddMember(r.Context(), projectID, targetID); cacheErr != nil && h.log != nil {
			h.log.Warn("failed to update membership cache on member add", zap.Error(cacheErr))
		}
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"project_id": projectID.String(),
		"user_id":    targetID.String(),
	})
}

// UpdatePlan handles PATCH /v1/projects/{id}/plan.
func (h *ProjectHandler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	actorID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	var req updateProjectPlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	planName := strings.TrimSpace(req.Plan)
	if planName == "" {
		writeJSONError(w, http.StatusBadRequest, "plan is required")
		return
	}

	proj, plan, err := h.repo.UpdateProjectPlan(r.Context(), projectID, actorID, planName)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			writeJSONError(w, http.StatusNotFound, "project not found")
		case errors.Is(err, domain.ErrForbidden):
			writeJSONError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, domain.ErrInvalidInput):
			writeJSONError(w, http.StatusBadRequest, "invalid plan")
		default:
			h.logError("failed to update project plan", err)
			writeJSONError(w, http.StatusInternalServerError, "failed to update project plan")
		}
		return
	}

	if h.planCache != nil {
		if cacheErr := h.planCache.SetProjectPlan(r.Context(), proj.ID, plan); cacheErr != nil && h.log != nil {
			h.log.Warn("failed to update plan cache on plan change", zap.Error(cacheErr))
		}
	}

	writeJSON(w, http.StatusOK, toProjectDTO(proj))
}

func (h *ProjectHandler) logError(msg string, err error) {
	if h.log != nil {
		h.log.Error(msg, zap.Error(err))
	}
}

func toProjectDTO(p domain.Project) projectDTO {
	return projectDTO{
		ID:        p.ID,
		Name:      p.Name,
		Plan:      p.Plan,
		CreatedAt: p.CreatedAt,
	}
}
