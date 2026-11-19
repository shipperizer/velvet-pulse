package http

import (
	"go.uber.org/zap"
	"net/http"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

// PlanHandler serves plan catalog endpoints.
type PlanHandler struct {
	repo domain.PlanRepository
	log  *zap.Logger
}

// NewPlanHandler constructs a PlanHandler.
func NewPlanHandler(repo domain.PlanRepository, log *zap.Logger) *PlanHandler {
	return &PlanHandler{
		repo: repo,
		log:  log,
	}
}

type planDTO struct {
	Name                   string `json:"name"`
	MaxRunningSandboxes    int32  `json:"max_running_sandboxes"`
	ProjectRateLimitPerMin int64  `json:"project_rate_limit_per_min"`
	UserRateLimitPerMin    int64  `json:"user_rate_limit_per_min"`
}

// List handles GET /v1/plans.
func (h *PlanHandler) List(w http.ResponseWriter, r *http.Request) {
	plans, err := h.repo.ListPlans(r.Context())
	if err != nil {
		if h.log != nil {
			h.log.Error("failed to list plans", zap.Error(err))
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to list plans")
		return
	}

	out := make([]planDTO, 0, len(plans))
	for _, p := range plans {
		out = append(out, planDTO{
			Name:                   p.Name,
			MaxRunningSandboxes:    p.MaxRunningSandboxes,
			ProjectRateLimitPerMin: p.ProjectRateLimitPerMin,
			UserRateLimitPerMin:    p.UserRateLimitPerMin,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"plans": out})
}
