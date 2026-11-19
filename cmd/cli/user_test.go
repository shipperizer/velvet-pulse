package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shipperizer/velvet-pulse/internal/domain"
)

type memoryUserRepo struct {
	users map[string]domain.User
	order []string
	err   error
}

func newMemoryUserRepo() *memoryUserRepo {
	return &memoryUserRepo{
		users: make(map[string]domain.User),
	}
}

func (m *memoryUserRepo) UpsertUserBySub(_ context.Context, sub string) (domain.User, error) {
	if m.err != nil {
		return domain.User{}, m.err
	}
	if u, ok := m.users[sub]; ok {
		return u, nil
	}
	u := domain.User{
		ID:        uuid.New(),
		Sub:       sub,
		CreatedAt: time.Now().UTC(),
	}
	m.users[sub] = u
	m.order = append(m.order, sub)
	return u, nil
}

func (m *memoryUserRepo) ListUsers(_ context.Context) ([]domain.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	out := make([]domain.User, 0, len(m.order))
	for _, sub := range m.order {
		if u, ok := m.users[sub]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (m *memoryUserRepo) DeleteUser(_ context.Context, id uuid.UUID) error {
	if m.err != nil {
		return m.err
	}
	for sub, u := range m.users {
		if u.ID == id {
			delete(m.users, sub)
			return nil
		}
	}
	return domain.ErrNotFound
}

func runCLICmd(repo domain.UserRepository, getenv func(string) string, args ...string) (string, string, error) {
	var stdout, stderr bytes.Buffer
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	opener := func(context.Context) (domain.UserRepository, func(), error) {
		return repo, func() {}, nil
	}
	cmd := newRootCmd(&stdout, &stderr, getenv, opener)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), err
}

func TestUserCommands(t *testing.T) {
	repo := newMemoryUserRepo()

	// Create new user.
	out, _, err := runCLICmd(repo, nil, "user", "create", "alice@example.com")
	if err != nil {
		t.Fatalf("user create failed: %v", err)
	}
	aliceID := strings.TrimSpace(out)
	if _, parseErr := uuid.Parse(aliceID); parseErr != nil {
		t.Fatalf("expected valid uuid output, got %q: %v", out, parseErr)
	}

	// Duplicate create returns existing user_id without creating a duplicate row.
	outDup, _, err := runCLICmd(repo, nil, "user", "create", "alice@example.com")
	if err != nil {
		t.Fatalf("duplicate user create failed: %v", err)
	}
	if strings.TrimSpace(outDup) != aliceID {
		t.Fatalf("expected existing user_id %q, got %q", aliceID, strings.TrimSpace(outDup))
	}

	// Create second user.
	out2, _, err := runCLICmd(repo, nil, "user", "create", "bob@example.com")
	if err != nil {
		t.Fatalf("second user create failed: %v", err)
	}
	bobID := strings.TrimSpace(out2)
	if bobID == aliceID {
		t.Fatalf("expected distinct user_id for second user")
	}

	// List users.
	listOut, _, err := runCLICmd(repo, nil, "user", "list")
	if err != nil {
		t.Fatalf("user list failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(listOut), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 user lines, got %d: %q", len(lines), listOut)
	}
	if lines[0] != aliceID+"\talice@example.com" {
		t.Fatalf("unexpected first line: %q", lines[0])
	}
	if lines[1] != bobID+"\tbob@example.com" {
		t.Fatalf("unexpected second line: %q", lines[1])
	}

	// Delete user.
	delOut, _, err := runCLICmd(repo, nil, "user", "delete", aliceID)
	if err != nil {
		t.Fatalf("user delete failed: %v", err)
	}
	if !strings.Contains(delOut, aliceID) {
		t.Fatalf("expected delete output to contain %q, got %q", aliceID, delOut)
	}

	// Delete missing user returns error.
	if _, _, err := runCLICmd(repo, nil, "user", "delete", aliceID); err == nil {
		t.Fatalf("expected error deleting non-existent user")
	}
}

func TestUserRepoError(t *testing.T) {
	repo := newMemoryUserRepo()
	repo.err = errors.New("db unavailable")

	if _, _, err := runCLICmd(repo, nil, "user", "create", "alice@example.com"); err == nil {
		t.Fatalf("expected error when repo fails on create")
	}
	if _, _, err := runCLICmd(repo, nil, "user", "list"); err == nil {
		t.Fatalf("expected error when repo fails on list")
	}
	if _, _, err := runCLICmd(repo, nil, "user", "delete", uuid.New().String()); err == nil {
		t.Fatalf("expected error when repo fails on delete")
	}
}

func TestUserCommandArgumentValidation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{
			name:    "user create missing arg",
			args:    []string{"user", "create"},
			wantErr: true,
		},
		{
			name:    "user create extra arg",
			args:    []string{"user", "create", "a@b.com", "extra"},
			wantErr: true,
		},
		{
			name:    "user create invalid email",
			args:    []string{"user", "create", "not-an-email"},
			wantErr: true,
		},
		{
			name:    "user create empty email",
			args:    []string{"user", "create", "   "},
			wantErr: true,
		},
		{
			name:    "user create valid email",
			args:    []string{"user", "create", "valid@example.com"},
			wantErr: false,
		},
		{
			name:    "user list extra arg",
			args:    []string{"user", "list", "unexpected"},
			wantErr: true,
		},
		{
			name:    "user list valid",
			args:    []string{"user", "list"},
			wantErr: false,
		},
		{
			name:    "user delete missing arg",
			args:    []string{"user", "delete"},
			wantErr: true,
		},
		{
			name:    "user delete invalid uuid",
			args:    []string{"user", "delete", "not-a-uuid"},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemoryUserRepo()
			_, _, err := runCLICmd(repo, nil, tc.args...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("args %v: got err=%v, wantErr=%v", tc.args, err, tc.wantErr)
			}
		})
	}
}
