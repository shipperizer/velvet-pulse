package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

const (
	stateCookieName = "oauth_state"
	stateTTL        = 5 * time.Minute
	stateByteLen    = 32
)

// OAuthExchanger wraps oauth2.Config with a bounded HTTP client and request timeout.
type OAuthExchanger struct {
	config     *oauth2.Config
	httpClient *http.Client
	timeout    time.Duration
}

// NewOAuthExchanger creates an OAuthExchanger for the given OAuth2 configuration.
func NewOAuthExchanger(cfg *oauth2.Config, httpClient *http.Client, timeout time.Duration) *OAuthExchanger {
	return &OAuthExchanger{
		config:     cfg,
		httpClient: httpClient,
		timeout:    timeout,
	}
}

// AuthCodeURL returns the provider authorization URL for the given CSRF state.
func (e *OAuthExchanger) AuthCodeURL(state string) string {
	return e.config.AuthCodeURL(state)
}

// Exchange exchanges an authorization code for an OAuth2 token within a bounded timeout.
func (e *OAuthExchanger) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
	opCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	opCtx = context.WithValue(opCtx, oauth2.HTTPClient, e.httpClient)
	tok, err := e.config.Exchange(opCtx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange authorization code: %v", err)
	}
	return tok, nil
}

// Handler serves OAuth2 login, callback, and authenticated identity endpoints.
type Handler struct {
	states       StateStore
	exchanger    TokenExchanger
	cookieSecure bool
	log          *zap.Logger
}

// NewHandler constructs an auth Handler with injected state store and token exchanger.
func NewHandler(states StateStore, exchanger TokenExchanger, cookieSecure bool, log *zap.Logger) *Handler {
	return &Handler{
		states:       states,
		exchanger:    exchanger,
		cookieSecure: cookieSecure,
		log:          log,
	}
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Login starts the OAuth2 authorization-code flow by storing a one-time state in Redis
// and setting a matching HttpOnly cookie before redirecting to the OAuth2 provider.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	state, err := generateState()
	if err != nil {
		h.logError("failed to generate oauth state", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to start login")
		return
	}

	if err := h.states.Save(r.Context(), state, stateTTL); err != nil {
		h.logError("failed to save oauth state", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to start login")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/auth/callback",
		MaxAge:   int(stateTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, h.exchanger.AuthCodeURL(state), http.StatusFound)
}

// Callback verifies the double-submit state (cookie + atomic Redis GETDEL),
// exchanges the authorization code for tokens, and returns the token payload as JSON.
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	queryState := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	cookie, err := r.Cookie(stateCookieName)
	if err != nil || queryState == "" || cookie.Value == "" ||
		subtle.ConstantTimeCompare([]byte(queryState), []byte(cookie.Value)) != 1 {
		writeJSONError(w, http.StatusBadRequest, "invalid oauth state")
		return
	}

	ok, err := h.states.Consume(r.Context(), queryState)
	if err != nil {
		h.logError("failed to consume oauth state", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to verify oauth state")
		return
	}
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "invalid or expired oauth state")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    "",
		Path:     "/auth/callback",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	if code == "" {
		writeJSONError(w, http.StatusBadRequest, "missing authorization code")
		return
	}

	tok, err := h.exchanger.Exchange(r.Context(), code)
	if err != nil {
		h.logError("failed to exchange authorization code", err)
		writeJSONError(w, http.StatusUnauthorized, "oauth token exchange failed")
		return
	}

	var expiresIn int64
	if !tok.Expiry.IsZero() {
		expiresIn = max(int64(time.Until(tok.Expiry).Seconds()), 0)
	}

	tokenType := tok.TokenType
	if tokenType == "" {
		tokenType = "Bearer"
	}

	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenType:    tokenType,
		ExpiresIn:    expiresIn,
	})
}

func (h *Handler) logError(msg string, err error) {
	if h.log != nil {
		h.log.Error(msg, zap.Error(err))
	}
}

func generateState() (string, error) {
	buf := make([]byte, stateByteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("cannot read random bytes: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
