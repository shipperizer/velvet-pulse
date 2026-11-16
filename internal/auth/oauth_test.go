package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

type memoryStateStore struct {
	states  map[string]bool
	saveErr error
	consErr error
}

func (m *memoryStateStore) Save(_ context.Context, state string, _ time.Duration) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.states[state] = true
	return nil
}

func (m *memoryStateStore) Consume(_ context.Context, state string) (bool, error) {
	if m.consErr != nil {
		return false, m.consErr
	}
	if !m.states[state] {
		return false, nil
	}
	delete(m.states, state)
	return true, nil
}

type fakeExchanger struct {
	authURL     string
	token       *oauth2.Token
	exchangeErr error
}

func (f *fakeExchanger) AuthCodeURL(state string) string {
	return f.authURL + "?state=" + state
}

func (f *fakeExchanger) Exchange(_ context.Context, _ string) (*oauth2.Token, error) {
	if f.exchangeErr != nil {
		return nil, f.exchangeErr
	}
	return f.token, nil
}

func TestHandlerLogin(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	tests := []struct {
		name     string
		saveErr  error
		wantCode int
	}{
		{
			name:     "successful login redirect",
			wantCode: http.StatusFound,
		},
		{
			name:     "redis failure returns 500",
			saveErr:  errors.New("redis down"),
			wantCode: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &memoryStateStore{
				states:  make(map[string]bool),
				saveErr: tc.saveErr,
			}
			exchanger := &fakeExchanger{authURL: "http://localhost:4444/oauth2/auth"}
			h := NewHandler(store, exchanger, false, discardLog)

			req := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
			rec := httptest.NewRecorder()
			h.Login(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
			if tc.wantCode != http.StatusFound {
				return
			}

			cookies := rec.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != stateCookieName {
				t.Fatalf("expected single %s cookie, got %v", stateCookieName, cookies)
			}
			if !cookies[0].HttpOnly {
				t.Errorf("expected HttpOnly cookie")
			}
			if !store.states[cookies[0].Value] {
				t.Errorf("expected state %q to be saved in store", cookies[0].Value)
			}
			loc := rec.Header().Get("Location")
			if !strings.Contains(loc, "state="+cookies[0].Value) {
				t.Errorf("redirect location %q missing state %q", loc, cookies[0].Value)
			}
		})
	}
}

func TestHandlerCallback(t *testing.T) {
	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))

	tests := []struct {
		name        string
		query       string
		cookieState string
		storeState  string
		exchangeErr error
		wantCode    int
	}{
		{
			name:        "valid callback returns tokens",
			query:       "?state=abc&code=xyz",
			cookieState: "abc",
			storeState:  "abc",
			wantCode:    http.StatusOK,
		},
		{
			name:        "missing cookie returns 400",
			query:       "?state=abc&code=xyz",
			cookieState: "",
			storeState:  "abc",
			wantCode:    http.StatusBadRequest,
		},
		{
			name:        "mismatched cookie returns 400",
			query:       "?state=abc&code=xyz",
			cookieState: "different",
			storeState:  "abc",
			wantCode:    http.StatusBadRequest,
		},
		{
			name:        "missing state in redis returns 400",
			query:       "?state=abc&code=xyz",
			cookieState: "abc",
			storeState:  "",
			wantCode:    http.StatusBadRequest,
		},
		{
			name:        "missing code returns 400",
			query:       "?state=abc",
			cookieState: "abc",
			storeState:  "abc",
			wantCode:    http.StatusBadRequest,
		},
		{
			name:        "upstream exchange failure returns 401",
			query:       "?state=abc&code=bad",
			cookieState: "abc",
			storeState:  "abc",
			exchangeErr: errors.New("invalid_grant"),
			wantCode:    http.StatusUnauthorized,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &memoryStateStore{states: make(map[string]bool)}
			if tc.storeState != "" {
				store.states[tc.storeState] = true
			}
			exchanger := &fakeExchanger{
				token: &oauth2.Token{
					AccessToken:  "jwt-access-token",
					RefreshToken: "refresh-tok",
					TokenType:    "Bearer",
					Expiry:       time.Now().Add(time.Hour),
				},
				exchangeErr: tc.exchangeErr,
			}
			h := NewHandler(store, exchanger, false, discardLog)

			req := httptest.NewRequest(http.MethodGet, "/auth/callback"+tc.query, nil)
			if tc.cookieState != "" {
				req.AddCookie(&http.Cookie{Name: stateCookieName, Value: tc.cookieState})
			}
			rec := httptest.NewRecorder()
			h.Callback(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantCode, rec.Body.String())
			}

			if tc.wantCode == http.StatusOK {
				var body tokenResponse
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("failed to decode body: %v", err)
				}
				if body.AccessToken != "jwt-access-token" {
					t.Errorf("AccessToken = %q, want jwt-access-token", body.AccessToken)
				}
				if store.states[tc.storeState] {
					t.Errorf("expected state to be consumed from store")
				}
			}
		})
	}
}
