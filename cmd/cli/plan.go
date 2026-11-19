package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type planRepoOpener func(ctx context.Context) (domain.PlanRepository, func(), error)

func newPlanCmd(openRepo planRepoOpener) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Manage platform plan tiers",
	}

	cmd.AddCommand(
		newPlanCreateCmd(openRepo),
		newPlanListCmd(openRepo),
	)

	return cmd
}

func newPlanCreateCmd(openRepo planRepoOpener) *cobra.Command {
	var (
		maxSandboxes     int32
		projectRateLimit int64
		userRateLimit    int64
	)

	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create or update a plan tier",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return errors.New("invalid plan name: must not be empty")
			}
			if maxSandboxes <= 0 {
				return errors.New("invalid --max-sandboxes: must be positive")
			}
			if projectRateLimit <= 0 {
				return errors.New("invalid --project-rate-limit: must be positive")
			}
			if userRateLimit <= 0 {
				return errors.New("invalid --user-rate-limit: must be positive")
			}

			repo, cleanup, err := openRepo(cmd.Context())
			if err != nil {
				return err
			}
			defer cleanup()

			plan, err := repo.UpsertPlan(cmd.Context(), domain.Plan{
				Name:                   name,
				MaxRunningSandboxes:    maxSandboxes,
				ProjectRateLimitPerMin: projectRateLimit,
				UserRateLimitPerMin:    userRateLimit,
			})
			if err != nil {
				return fmt.Errorf("failed to create plan: %v", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s\tsandboxes=%d\tproject_rpm=%d\tuser_rpm=%d\n",
				plan.Name, plan.MaxRunningSandboxes, plan.ProjectRateLimitPerMin, plan.UserRateLimitPerMin)
			return nil
		},
	}

	cmd.Flags().Int32Var(&maxSandboxes, "max-sandboxes", 0, "Maximum concurrent running sandboxes")
	cmd.Flags().Int64Var(&projectRateLimit, "project-rate-limit", 0, "Project requests per minute limit")
	cmd.Flags().Int64Var(&userRateLimit, "user-rate-limit", 0, "User requests per minute limit on project routes")

	return cmd
}

func newPlanListCmd(openRepo planRepoOpener) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all configured plan tiers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repo, cleanup, err := openRepo(cmd.Context())
			if err != nil {
				return err
			}
			defer cleanup()

			plans, err := repo.ListPlans(cmd.Context())
			if err != nil {
				return fmt.Errorf("failed to list plans: %v", err)
			}

			for _, p := range plans {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\tsandboxes=%d\tproject_rpm=%d\tuser_rpm=%d\n",
					p.Name, p.MaxRunningSandboxes, p.ProjectRateLimitPerMin, p.UserRateLimitPerMin)
			}
			return nil
		},
	}
}
