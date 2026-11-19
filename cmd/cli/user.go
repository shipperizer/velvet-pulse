package main

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type userRepoOpener func(ctx context.Context) (domain.UserRepository, func(), error)

func newUserCmd(openRepo userRepoOpener) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "Manage platform users",
	}

	cmd.AddCommand(
		newUserCreateCmd(openRepo),
		newUserListCmd(openRepo),
		newUserDeleteCmd(openRepo),
	)

	return cmd
}

func newUserCreateCmd(openRepo userRepoOpener) *cobra.Command {
	return &cobra.Command{
		Use:   "create <email>",
		Short: "Create or resolve a user by email subject",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			email, err := validateEmail(args[0])
			if err != nil {
				return err
			}

			repo, cleanup, err := openRepo(cmd.Context())
			if err != nil {
				return err
			}
			defer cleanup()

			user, err := repo.UpsertUserBySub(cmd.Context(), email)
			if err != nil {
				return fmt.Errorf("failed to create user: %v", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", user.ID)
			return nil
		},
	}
}

func newUserListCmd(openRepo userRepoOpener) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all users",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repo, cleanup, err := openRepo(cmd.Context())
			if err != nil {
				return err
			}
			defer cleanup()

			users, err := repo.ListUsers(cmd.Context())
			if err != nil {
				return fmt.Errorf("failed to list users: %v", err)
			}

			for _, u := range users {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", u.ID, u.Sub)
			}
			return nil
		},
	}
}

func newUserDeleteCmd(openRepo userRepoOpener) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <user_id>",
		Short: "Delete a user by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := uuid.Parse(strings.TrimSpace(args[0]))
			if err != nil {
				return fmt.Errorf("invalid user id: %v", err)
			}

			repo, cleanup, err := openRepo(cmd.Context())
			if err != nil {
				return err
			}
			defer cleanup()

			if err := repo.DeleteUser(cmd.Context(), id); err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("cannot delete user: user %s not found", id)
				}
				return fmt.Errorf("failed to delete user: %v", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", id)
			return nil
		},
	}
}

func validateEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("invalid email: must not be empty")
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed || !strings.Contains(trimmed, "@") {
		return "", fmt.Errorf("invalid email %q", raw)
	}
	return trimmed, nil
}
