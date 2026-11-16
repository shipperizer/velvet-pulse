// internal/auth/state_property_test.go
package auth

import (
	"strings"
	"testing"
	"testing/quick"
)

func TestGenerateState_Quick(t *testing.T) {
	f := func(_ int) bool {
		s, err := generateState()
		if err != nil {
			return false
		}
		if len(s) != 43 {
			return false
		}
		for _, r := range s {
			if !(('A' <= r && r <= 'Z') || ('a' <= r && r <= 'z') ||
				('0' <= r && r <= '9') || r == '-' || r == '_') {
				return false
			}
		}
		return !strings.Contains(s, "=")
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}
