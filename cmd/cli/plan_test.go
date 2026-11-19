package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type memoryPlanRepo struct {
	plans map[string]domain.Plan
	order []string
	err   error
}

func newMemoryPlanRepo() *memoryPlanRepo {
	return &memoryPlanRepo{
		plans: make(map[string]domain.Plan),
	}
}

func (m *memoryPlanRepo) UpsertPlan(_ context.Context, plan domain.Plan) (domain.Plan, error) {
	if m.err != nil {
		return domain.Plan{}, m.err
	}
	if _, exists := m.plans[plan.Name]; !exists {
		m.order = append(m.order, plan.Name)
	}
	m.plans[plan.Name] = plan
	return plan, nil
}

func (m *memoryPlanRepo) ListPlans(_ context.Context) ([]domain.Plan, error) {
	if m.err != nil {
		return nil, m.err
	}
	out := make([]domain.Plan, 0, len(m.order))
	for _, name := range m.order {
		out = append(out, m.plans[name])
	}
	return out, nil
}

func (m *memoryPlanRepo) GetProjectPlan(_ context.Context, _ uuid.UUID) (domain.Plan, error) {
	return domain.Plan{}, m.err
}

func runPlanCLICmd(repo domain.PlanRepository, args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	planOpener := func(context.Context) (domain.PlanRepository, func(), error) {
		return repo, func() {}, nil
	}
	cmd := newRootCmd(&stdout, &stderr, func(string) string { return "" }, nil, planOpener)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), err
}

func TestPlanCommands(t *testing.T) {
	repo := newMemoryPlanRepo()

	out, _, err := runPlanCLICmd(repo, "plan", "create", "enterprise",
		"--max-sandboxes", "200",
		"--project-rate-limit", "50000",
		"--user-rate-limit", "20000",
	)
	if err != nil {
		t.Fatalf("plan create failed: %v", err)
	}
	if !strings.Contains(out, "enterprise\tsandboxes=200\tproject_rpm=50000\tuser_rpm=20000") {
		t.Fatalf("unexpected plan create output: %q", out)
	}

	listOut, _, err := runPlanCLICmd(repo, "plan", "list")
	if err != nil {
		t.Fatalf("plan list failed: %v", err)
	}
	if !strings.Contains(listOut, "enterprise\tsandboxes=200\tproject_rpm=50000\tuser_rpm=20000") {
		t.Fatalf("unexpected plan list output: %q", listOut)
	}
}

func TestPlanCommandValidation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		repoErr error
		wantErr bool
	}{
		{
			name:    "missing plan name",
			args:    []string{"plan", "create"},
			wantErr: true,
		},
		{
			name:    "empty plan name",
			args:    []string{"plan", "create", "  ", "--max-sandboxes", "10", "--project-rate-limit", "100", "--user-rate-limit", "50"},
			wantErr: true,
		},
		{
			name:    "zero max-sandboxes",
			args:    []string{"plan", "create", "scale", "--max-sandboxes", "0", "--project-rate-limit", "100", "--user-rate-limit", "50"},
			wantErr: true,
		},
		{
			name:    "zero project-rate-limit",
			args:    []string{"plan", "create", "scale", "--max-sandboxes", "10", "--project-rate-limit", "0", "--user-rate-limit", "50"},
			wantErr: true,
		},
		{
			name:    "zero user-rate-limit",
			args:    []string{"plan", "create", "scale", "--max-sandboxes", "10", "--project-rate-limit", "100", "--user-rate-limit", "0"},
			wantErr: true,
		},
		{
			name:    "repo error on list",
			args:    []string{"plan", "list"},
			repoErr: errors.New("db down"),
			wantErr: true,
		},
		{
			name:    "list extra arg",
			args:    []string{"plan", "list", "extra"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemoryPlanRepo()
			repo.err = tc.repoErr
			_, _, err := runPlanCLICmd(repo, tc.args...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("args %v: got err=%v, wantErr=%v", tc.args, err, tc.wantErr)
			}
		})
	}
}
