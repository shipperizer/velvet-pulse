package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"golang.org/x/oauth2"

	"github.com/shipperizer/e2b/internal/auth"
	apitransport "github.com/shipperizer/e2b/internal/http"
)

func TestRedisAuthFlowIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	redisCtr, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() {
		if termErr := redisCtr.Terminate(context.Background()); termErr != nil {
			t.Logf("failed to terminate redis container: %v", termErr)
		}
	})

	connStr, err := redisCtr.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("failed to get redis connection string: %v", err)
	}
	opts, err := redis.ParseURL(connStr)
	if err != nil {
		t.Fatalf("failed to parse redis url: %v", err)
	}
	redisClient := redis.NewClient(opts)
	t.Cleanup(func() { _ = redisClient.Close() })

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}
	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		t.Fatalf("failed to build public JWK: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "int-kid-1")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, jwk.ForSignature)

	keySet := jwk.NewSet()
	_ = keySet.AddKey(pubJWK)

	signingKey, err := jwk.FromRaw(privKey)
	if err != nil {
		t.Fatalf("failed to build signing JWK: %v", err)
	}
	_ = signingKey.Set(jwk.KeyIDKey, "int-kid-1")

	var providerURL string
	providerMux := http.NewServeMux()
	providerMux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	})
	providerMux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("code") != "valid-auth-code" {
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		tok, buildErr := jwt.NewBuilder().
			Issuer(providerURL).
			Subject("foo@bar.com").
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Build()
		if buildErr != nil {
			http.Error(w, "jwt error", http.StatusInternalServerError)
			return
		}
		signed, signErr := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
		if signErr != nil {
			http.Error(w, "sign error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  string(signed),
			"refresh_token": "refresh-1",
			"token_type":    "Bearer",
			"expires_in":    3600,
		})
	})

	providerSrv := httptest.NewServer(providerMux)
	defer providerSrv.Close()
	providerURL = providerSrv.URL

	discardLog := slog.New(slog.NewTextHandler(io.Discard, nil))
	oauthCfg := &oauth2.Config{
		ClientID:     "e2b-assignment",
		ClientSecret: "e2b-assignment-secret",
		RedirectURL:  "http://localhost:8080/auth/callback",
		Scopes:       []string{"openid", "offline"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  providerURL + "/oauth2/auth",
			TokenURL: providerURL + "/oauth2/token",
		},
	}

	stateStore := auth.NewRedisStateStore(redisClient, 2*time.Second)
	exchanger := auth.NewOAuthExchanger(oauthCfg, providerSrv.Client(), 5*time.Second)
	authHandler := auth.NewHandler(stateStore, exchanger, false, discardLog)

	validator, err := auth.NewJWKSValidator(ctx, providerURL+"/.well-known/jwks.json", providerURL, providerSrv.Client(), 5*time.Second)
	if err != nil {
		t.Fatalf("NewJWKSValidator failed: %v", err)
	}
	metricsHandler, err := apitransport.NewMetricsHandler()
	if err != nil {
		t.Fatalf("NewMetricsHandler failed: %v", err)
	}

	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger:         discardLog,
		RedisTimeout:   2 * time.Second,
		MetricsHandler: metricsHandler,
		Readiness: apitransport.ReadinessFunc(func(checkCtx context.Context) error {
			return redisClient.Ping(checkCtx).Err()
		}),
		Auth: &apitransport.AuthRoutes{
			Login:      authHandler.Login,
			Callback:   authHandler.Callback,
			Me:         auth.Me,
			Middleware: auth.BearerAuth(validator, discardLog),
		},
	})

	apiSrv := httptest.NewServer(router)
	defer apiSrv.Close()

	client := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 1. Check /status returns 200 OK with live Redis.
	statusResp, err := client.Get(apiSrv.URL + "/status")
	if err != nil {
		t.Fatalf("GET /status failed: %v", err)
	}
	_ = statusResp.Body.Close()
	if statusResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /status = %d, want 200", statusResp.StatusCode)
	}

	// 2. Start /auth/login and capture state cookie + redirect location.
	loginResp, err := client.Get(apiSrv.URL + "/auth/login")
	if err != nil {
		t.Fatalf("GET /auth/login failed: %v", err)
	}
	_ = loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusFound {
		t.Fatalf("GET /auth/login = %d, want 302", loginResp.StatusCode)
	}

	loc, err := url.Parse(loginResp.Header.Get("Location"))
	if err != nil {
		t.Fatalf("invalid redirect location: %v", err)
	}
	state := loc.Query().Get("state")
	if state == "" {
		t.Fatalf("expected non-empty state in redirect URL")
	}

	var stateCookie *http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == "oauth_state" {
			stateCookie = c
			break
		}
	}
	if stateCookie == nil {
		t.Fatalf("expected oauth_state cookie")
	}

	// 3. Complete /auth/callback with cookie + state.
	cbReq, err := http.NewRequest(http.MethodGet, apiSrv.URL+"/auth/callback?code=valid-auth-code&state="+url.QueryEscape(state), nil)
	if err != nil {
		t.Fatalf("failed to build callback request: %v", err)
	}
	cbReq.AddCookie(stateCookie)

	cbResp, err := client.Do(cbReq)
	if err != nil {
		t.Fatalf("GET /auth/callback failed: %v", err)
	}
	defer func() { _ = cbResp.Body.Close() }()
	if cbResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/callback = %d, want 200", cbResp.StatusCode)
	}

	var tokBody struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(cbResp.Body).Decode(&tokBody); err != nil {
		t.Fatalf("failed to decode callback response: %v", err)
	}
	if tokBody.AccessToken == "" {
		t.Fatalf("expected non-empty access_token")
	}

	// 4. Replaying /auth/callback with same state and cookie must fail (400).
	replayReq, _ := http.NewRequest(http.MethodGet, apiSrv.URL+"/auth/callback?code=valid-auth-code&state="+url.QueryEscape(state), nil)
	replayReq.AddCookie(stateCookie)
	replayResp, err := client.Do(replayReq)
	if err != nil {
		t.Fatalf("replay request failed: %v", err)
	}
	_ = replayResp.Body.Close()
	if replayResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("replayed callback = %d, want 400", replayResp.StatusCode)
	}

	// 5. Call protected /auth/me with Bearer access_token.
	meReq, _ := http.NewRequest(http.MethodGet, apiSrv.URL+"/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+tokBody.AccessToken)
	meResp, err := client.Do(meReq)
	if err != nil {
		t.Fatalf("GET /auth/me failed: %v", err)
	}
	defer func() { _ = meResp.Body.Close() }()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /auth/me = %d, want 200", meResp.StatusCode)
	}

	var meBody map[string]string
	if err := json.NewDecoder(meResp.Body).Decode(&meBody); err != nil {
		t.Fatalf("failed to decode /auth/me response: %v", err)
	}
	if meBody["sub"] != "foo@bar.com" {
		t.Errorf("sub = %q, want foo@bar.com", meBody["sub"])
	}
}
