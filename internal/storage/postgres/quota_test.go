package postgres_test

import (
	"testing"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

func TestPlanMaxRunningSandboxesOverrides(t *testing.T) {
	tests := []struct {
		name      string
		plan      string
		overrides map[string]int32
		want      int32
	}{
		{name: "default free", plan: "free", want: 5},
		{name: "default pro", plan: "pro", want: 50},
		{name: "override free", plan: "free", overrides: map[string]int32{"free": 12}, want: 12},
		{name: "override pro", plan: "pro", overrides: map[string]int32{"pro": 200}, want: 200},
		{name: "fallback when plan missing in overrides", plan: "pro", overrides: map[string]int32{"free": 12}, want: 50},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.PlanMaxRunningSandboxes(tc.plan, tc.overrides)
			if got != tc.want {
				t.Errorf("PlanMaxRunningSandboxes(%q) = %d, want %d", tc.plan, got, tc.want)
			}
		})
	}
}
