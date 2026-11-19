package http

import (
	"errors"
	"go.uber.org/zap"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	"github.com/shipperizer/velvet-pulse/internal/domain"
)

// SandboxHandler serves sandbox lifecycle HTTP endpoints.
type SandboxHandler struct {
	repo domain.SandboxRepository
	log  *zap.Logger
}

// NewSandboxHandler constructs a SandboxHandler.
func NewSandboxHandler(repo domain.SandboxRepository, log *zap.Logger) *SandboxHandler {
	return &SandboxHandler{
		repo: repo,
		log:  log,
	}
}

type sandboxDTO struct {
	ID        uuid.UUID  `json:"id"`
	ProjectID uuid.UUID  `json:"project_id"`
	CreatedBy uuid.UUID  `json:"created_by"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StoppedAt *time.Time `json:"stopped_at,omitempty"`
}

// Create handles POST /v1/projects/{id}/sandboxes.
func (h *SandboxHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	sb, err := h.repo.CreateSandboxWithinQuota(r.Context(), projectID, userID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrForbidden):
			writeJSONError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, domain.ErrQuotaExceeded):
			writeJSONError(w, http.StatusTooManyRequests, "project sandbox quota exceeded")
		default:
			h.logError("failed to create sandbox", err)
			writeJSONError(w, http.StatusInternalServerError, "failed to create sandbox")
		}
		return
	}

	writeJSON(w, http.StatusCreated, toSandboxDTO(sb))
}

// List handles GET /v1/projects/{id}/sandboxes.
func (h *SandboxHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid project id")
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

	sandboxes, err := h.repo.ListSandboxesByProject(r.Context(), projectID, userID, cursor, limit+1)
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}
		h.logError("failed to list sandboxes", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to list sandboxes")
		return
	}

	var nextCursor string
	if len(sandboxes) > int(limit) {
		sandboxes = sandboxes[:limit]
		nextCursor = sandboxes[len(sandboxes)-1].ID.String()
	}

	out := make([]sandboxDTO, 0, len(sandboxes))
	for _, s := range sandboxes {
		out = append(out, toSandboxDTO(s))
	}

	resp := map[string]any{"sandboxes": out}
	if nextCursor != "" {
		resp["next_cursor"] = nextCursor
	}
	writeJSON(w, http.StatusOK, resp)
}

// Stop handles DELETE /v1/sandboxes/{id}.
func (h *SandboxHandler) Stop(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	sandboxID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid sandbox id")
		return
	}

	sb, err := h.repo.StopSandbox(r.Context(), sandboxID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "sandbox not found")
			return
		}
		h.logError("failed to stop sandbox", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to stop sandbox")
		return
	}

	writeJSON(w, http.StatusOK, toSandboxDTO(sb))
}

func (h *SandboxHandler) logError(msg string, err error) {
	if h.log != nil {
		h.log.Error(msg, zap.Error(err))
	}
}

func toSandboxDTO(s domain.Sandbox) sandboxDTO {
	return sandboxDTO{
		ID:        s.ID,
		ProjectID: s.ProjectID,
		CreatedBy: s.CreatedBy,
		Status:    string(s.Status),
		CreatedAt: s.CreatedAt,
		StoppedAt: s.StoppedAt,
	}
}
