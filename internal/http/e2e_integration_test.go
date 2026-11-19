package http_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"github.com/redis/go-redis/v9"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"go.uber.org/zap"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	apitransport "github.com/shipperizer/velvet-pulse/internal/http"
	"github.com/shipperizer/velvet-pulse/internal/ratelimit"
	"github.com/shipperizer/velvet-pulse/internal/storage/postgres"
)

func TestEndToEndProjectsSandboxesAndRateLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pgCtr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("sandbox"),
		tcpostgres.WithUsername("sandbox"),
		tcpostgres.WithPassword("sandbox"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = pgCtr.Terminate(context.Background()) })

	redisCtr, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() { _ = redisCtr.Terminate(context.Background()) })

	pgURL, err := pgCtr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string failed: %v", err)
	}
	pool, err := pgxpool.New(ctx, pgURL)
	if err != nil {
		t.Fatalf("pgxpool.New failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.RunMigrations(ctx, pool, 10*time.Second); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}

	redisURL, err := redisCtr.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("redis connection string failed: %v", err)
	}
	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("redis.ParseURL failed: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	t.Cleanup(func() { _ = redisClient.Close() })

	// Set up JWKS + RS256 signer
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed: %v", err)
	}
	pubJWK, err := jwk.FromRaw(privKey.PublicKey)
	if err != nil {
		t.Fatalf("jwk.FromRaw failed: %v", err)
	}
	_ = pubJWK.Set(jwk.KeyIDKey, "e2e-kid")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, jwk.ForSignature)
	keySet := jwk.NewSet()
	_ = keySet.AddKey(pubJWK)

	signingKey, err := jwk.FromRaw(privKey)
	if err != nil {
		t.Fatalf("signingKey failed: %v", err)
	}
	_ = signingKey.Set(jwk.KeyIDKey, "e2e-kid")

	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	}))
	defer jwksSrv.Close()

	const issuer = "http://localhost:4444"
	signFor := func(sub string) string {
		tok, _ := jwt.NewBuilder().
			Issuer(issuer).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Build()
		b, _ := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
		return string(b)
	}

	discardLog := zap.NewNop()
	repo := postgres.NewRepository(pool, 3*time.Second)
	cache := auth.NewRedisMembershipCache(redisClient, repo, 2*time.Second, discardLog)
	limiter := ratelimit.NewSlidingWindowLimiter(redisClient, 2*time.Second)
	validator, err := auth.NewJWKSValidator(ctx, jwksSrv.URL, issuer, jwksSrv.Client(), 5*time.Second)
	if err != nil {
		t.Fatalf("NewJWKSValidator failed: %v", err)
	}
	metricsHandler, err := apitransport.NewMetricsHandler()
	if err != nil {
		t.Fatalf("NewMetricsHandler failed: %v", err)
	}

	bearerMW := auth.BearerAuth(validator, discardLog)
	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger:         discardLog,
		RedisTimeout:   2 * time.Second,
		MetricsHandler: metricsHandler,
		Readiness: apitransport.ReadinessFunc(func(checkCtx context.Context) error {
			if err := redisClient.Ping(checkCtx).Err(); err != nil {
				return err
			}
			return pool.Ping(checkCtx)
		}),
		V1: &apitransport.V1Routes{
			BearerAuth:       bearerMW,
			ProvisionUser:    auth.ProvisionUser(repo, discardLog),
			UserRateLimit:    ratelimit.UserEndpointMiddleware(limiter, 50, discardLog),
			ProjectRateLimit: ratelimit.ProjectMiddleware(limiter, 100, discardLog),
			RequireMember:    auth.RequireProjectMember(cache, discardLog),
			Projects:         apitransport.NewProjectHandler(repo, cache, discardLog),
			Sandboxes:        apitransport.NewSandboxHandler(repo, discardLog),
		},
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	doReq := func(method, path, token string, body any) *http.Response {
		var r io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			r = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, srv.URL+path, r)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return resp
	}

	// 1. /status checks both Postgres + Redis
	resp := doReq(http.MethodGet, "/status", "", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/status = %d, want 200", resp.StatusCode)
	}

	tokAlice := signFor("alice@example.com")
	tokBob := signFor("bob@example.com")

	// 2. Provision Bob by calling GET /v1/projects
	resp = doReq(http.MethodGet, "/v1/projects", tokBob, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bob GET /v1/projects = %d, want 200", resp.StatusCode)
	}
	bob, err := repo.UpsertUserBySub(ctx, "bob@example.com")
	if err != nil {
		t.Fatalf("failed to lookup bob: %v", err)
	}

	// 3. Alice creates a project
	resp = doReq(http.MethodPost, "/v1/projects", tokAlice, map[string]string{"name": "e2e-proj"})
	var proj struct {
		ID uuid.UUID `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&proj)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("alice POST /v1/projects = %d, want 201", resp.StatusCode)
	}

	// 4. Bob is not a member yet -> 403
	resp = doReq(http.MethodGet, "/v1/projects/"+proj.ID.String()+"/sandboxes", tokBob, nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-member bob GET sandboxes = %d, want 403", resp.StatusCode)
	}

	// 5. Alice adds Bob -> 201
	resp = doReq(http.MethodPost, "/v1/projects/"+proj.ID.String()+"/members", tokAlice, map[string]string{"user_id": bob.ID.String()})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add bob = %d, want 201", resp.StatusCode)
	}

	// 6. Bob creates a sandbox -> 201
	resp = doReq(http.MethodPost, "/v1/projects/"+proj.ID.String()+"/sandboxes", tokBob, nil)
	var sb struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&sb)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || sb.Status != "running" {
		t.Fatalf("bob create sandbox = %d (%s), want 201 (running)", resp.StatusCode, sb.Status)
	}

	// 7. Alice stops Bob's sandbox -> 200 (stopped)
	resp = doReq(http.MethodDelete, "/v1/sandboxes/"+sb.ID.String(), tokAlice, nil)
	_ = json.NewDecoder(resp.Body).Decode(&sb)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || sb.Status != "stopped" {
		t.Fatalf("alice stop sandbox = %d (%s), want 200 (stopped)", resp.StatusCode, sb.Status)
	}
}

func TestMultiUserProjectRateLimitIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pgCtr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("sandbox"),
		tcpostgres.WithUsername("sandbox"),
		tcpostgres.WithPassword("sandbox"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = pgCtr.Terminate(context.Background()) })

	redisCtr, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() { _ = redisCtr.Terminate(context.Background()) })

	pgURL, err := pgCtr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string failed: %v", err)
	}
	pool, err := pgxpool.New(ctx, pgURL)
	if err != nil {
		t.Fatalf("pgxpool.New failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.RunMigrations(ctx, pool, 10*time.Second); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}

	redisURL, err := redisCtr.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("redis connection string failed: %v", err)
	}
	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("redis.ParseURL failed: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	t.Cleanup(func() { _ = redisClient.Close() })

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed: %v", err)
	}
	pubJWK, _ := jwk.FromRaw(privKey.PublicKey)
	_ = pubJWK.Set(jwk.KeyIDKey, "multi-kid")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, jwk.ForSignature)
	keySet := jwk.NewSet()
	_ = keySet.AddKey(pubJWK)

	signingKey, _ := jwk.FromRaw(privKey)
	_ = signingKey.Set(jwk.KeyIDKey, "multi-kid")

	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	}))
	defer jwksSrv.Close()

	const issuer = "http://localhost:4444"
	signFor := func(sub string) string {
		tok, _ := jwt.NewBuilder().
			Issuer(issuer).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Build()
		b, _ := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
		return string(b)
	}

	discardLog := zap.NewNop()
	repo := postgres.NewRepository(pool, 3*time.Second)
	cache := auth.NewRedisMembershipCache(redisClient, repo, 2*time.Second, discardLog)
	limiter := ratelimit.NewSlidingWindowLimiter(redisClient, 2*time.Second)
	validator, err := auth.NewJWKSValidator(ctx, jwksSrv.URL, issuer, jwksSrv.Client(), 5*time.Second)
	if err != nil {
		t.Fatalf("NewJWKSValidator failed: %v", err)
	}

	// Per-user limit = 50 (won't trigger), per-project limit = 10 (shared across Alice + Bob).
	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger: discardLog,
		V1: &apitransport.V1Routes{
			BearerAuth:       auth.BearerAuth(validator, discardLog),
			ProvisionUser:    auth.ProvisionUser(repo, discardLog),
			UserRateLimit:    ratelimit.UserEndpointMiddleware(limiter, 50, discardLog),
			ProjectRateLimit: ratelimit.ProjectMiddleware(limiter, 10, discardLog),
			RequireMember:    auth.RequireProjectMember(cache, discardLog),
			Projects:         apitransport.NewProjectHandler(repo, cache, discardLog),
			Sandboxes:        apitransport.NewSandboxHandler(repo, discardLog),
		},
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	tokAlice := signFor("alice-spam@example.com")
	tokBob := signFor("bob-spam@example.com")

	// Provision Bob and create shared project owned by Alice
	bob, err := repo.UpsertUserBySub(ctx, "bob-spam@example.com")
	if err != nil {
		t.Fatalf("UpsertUserBySub failed: %v", err)
	}

	createReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/projects", bytes.NewReader([]byte(`{"name":"shared-spam-proj"}`)))
	createReq.Header.Set("Authorization", "Bearer "+tokAlice)
	createResp, err := srv.Client().Do(createReq)
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}
	var proj struct {
		ID uuid.UUID `json:"id"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&proj)
	_ = createResp.Body.Close()

	addReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/projects/"+proj.ID.String()+"/members",
		bytes.NewReader([]byte(`{"user_id":"`+bob.ID.String()+`"}`)))
	addReq.Header.Set("Authorization", "Bearer "+tokAlice)
	addResp, err := srv.Client().Do(addReq)
	if err != nil || addResp.StatusCode != http.StatusCreated {
		t.Fatalf("add bob failed: %v", err)
	}
	_ = addResp.Body.Close()

	// Both Alice and Bob concurrently spam GET /v1/projects/{id}/sandboxes (8 requests each = 16 total).
	var okCount atomic.Int32
	var throttledCount atomic.Int32
	var wg sync.WaitGroup

	spam := func(token string) {
		defer wg.Done()
		for i := 0; i < 8; i++ {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/projects/"+proj.ID.String()+"/sandboxes", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, reqErr := srv.Client().Do(req)
			if reqErr != nil {
				t.Errorf("spam request failed: %v", reqErr)
				continue
			}
			_ = resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusOK:
				okCount.Add(1)
			case http.StatusTooManyRequests:
				throttledCount.Add(1)
			default:
				t.Errorf("unexpected status %d", resp.StatusCode)
			}
		}
	}

	wg.Add(2)
	go spam(tokAlice)
	go spam(tokBob)
	wg.Wait()

	if okCount.Load() > 10 {
		t.Fatalf("expected at most 10 allowed requests across both users, got %d", okCount.Load())
	}
	if throttledCount.Load() < 6 {
		t.Fatalf("expected at least 6 throttled (429) requests across both users, got %d", throttledCount.Load())
	}
}

func TestHighThroughputPlanRateLimitIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pgCtr, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("sandbox"),
		tcpostgres.WithUsername("sandbox"),
		tcpostgres.WithPassword("sandbox"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = pgCtr.Terminate(context.Background()) })

	redisCtr, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() { _ = redisCtr.Terminate(context.Background()) })

	pgURL, err := pgCtr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string failed: %v", err)
	}
	pool, err := pgxpool.New(ctx, pgURL)
	if err != nil {
		t.Fatalf("pgxpool.New failed: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.RunMigrations(ctx, pool, 10*time.Second); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}

	redisURL, err := redisCtr.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("redis connection string failed: %v", err)
	}
	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("redis.ParseURL failed: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	t.Cleanup(func() { _ = redisClient.Close() })

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey failed: %v", err)
	}
	pubJWK, _ := jwk.FromRaw(privKey.PublicKey)
	_ = pubJWK.Set(jwk.KeyIDKey, "hp-kid")
	_ = pubJWK.Set(jwk.AlgorithmKey, jwa.RS256)
	_ = pubJWK.Set(jwk.KeyUsageKey, jwk.ForSignature)
	keySet := jwk.NewSet()
	_ = keySet.AddKey(pubJWK)

	signingKey, _ := jwk.FromRaw(privKey)
	_ = signingKey.Set(jwk.KeyIDKey, "hp-kid")

	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keySet)
	}))
	defer jwksSrv.Close()

	const issuer = "http://localhost:4444"
	signFor := func(sub string) string {
		tok, _ := jwt.NewBuilder().
			Issuer(issuer).
			Subject(sub).
			IssuedAt(time.Now().Add(-time.Minute)).
			Expiration(time.Now().Add(time.Hour)).
			Build()
		b, _ := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
		return string(b)
	}

	discardLog := zap.NewNop()
	repo := postgres.NewRepository(pool, 3*time.Second)
	cache := auth.NewRedisMembershipCache(redisClient, repo, 2*time.Second, discardLog)
	limiter := ratelimit.NewSlidingWindowLimiter(redisClient, 2*time.Second)
	validator, err := auth.NewJWKSValidator(ctx, jwksSrv.URL, issuer, jwksSrv.Client(), 5*time.Second)
	if err != nil {
		t.Fatalf("NewJWKSValidator failed: %v", err)
	}

	const planLimit = 10000
	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger: discardLog,
		V1: &apitransport.V1Routes{
			BearerAuth:       auth.BearerAuth(validator, discardLog),
			ProvisionUser:    auth.ProvisionUser(repo, discardLog),
			UserRateLimit:    ratelimit.UserEndpointMiddleware(limiter, planLimit, discardLog),
			ProjectRateLimit: ratelimit.ProjectMiddleware(limiter, planLimit, discardLog),
			RequireMember:    auth.RequireProjectMember(cache, discardLog),
			Projects:         apitransport.NewProjectHandler(repo, cache, discardLog),
			Sandboxes:        apitransport.NewSandboxHandler(repo, discardLog),
		},
	})

	srv := httptest.NewServer(router)
	defer srv.Close()

	tokAlice := signFor("alice-10k@example.com")
	tokBob := signFor("bob-10k@example.com")
	bob, err := repo.UpsertUserBySub(ctx, "bob-10k@example.com")
	if err != nil {
		t.Fatalf("UpsertUserBySub failed: %v", err)
	}

	createReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/projects", bytes.NewReader([]byte(`{"name":"high-plan-10k"}`)))
	createReq.Header.Set("Authorization", "Bearer "+tokAlice)
	createResp, err := srv.Client().Do(createReq)
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}
	var proj struct {
		ID uuid.UUID `json:"id"`
	}
	_ = json.NewDecoder(createResp.Body).Decode(&proj)
	_ = createResp.Body.Close()

	addReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/projects/"+proj.ID.String()+"/members",
		bytes.NewReader([]byte(`{"user_id":"`+bob.ID.String()+`"}`)))
	addReq.Header.Set("Authorization", "Bearer "+tokAlice)
	addResp, err := srv.Client().Do(addReq)
	if err != nil || addResp.StatusCode != http.StatusCreated {
		t.Fatalf("add bob failed: %v", err)
	}
	_ = addResp.Body.Close()

	// Fire 12,500 requests concurrently across Alice + Bob (20 workers, 625 requests each).
	const totalReqs = 12500
	const workers = 20
	perWorker := totalReqs / workers

	var okCount atomic.Int32
	var throttledCount atomic.Int32
	var wg sync.WaitGroup
	httpClient := &http.Client{
		Transport: &http.Transport{MaxIdleConnsPerHost: workers * 2},
		Timeout:   5 * time.Second,
	}

	start := time.Now()
	for w := 0; w < workers; w++ {
		tok := tokAlice
		if w%2 == 1 {
			tok = tokBob
		}
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/projects/"+proj.ID.String()+"/sandboxes", nil)
				req.Header.Set("Authorization", "Bearer "+token)
				resp, reqErr := httpClient.Do(req)
				if reqErr != nil {
					t.Errorf("request failed: %v", reqErr)
					continue
				}
				_ = resp.Body.Close()
				switch resp.StatusCode {
				case http.StatusOK:
					okCount.Add(1)
				case http.StatusTooManyRequests:
					throttledCount.Add(1)
				default:
					t.Errorf("unexpected status %d", resp.StatusCode)
				}
			}
		}(tok)
	}
	wg.Wait()
	end := time.Now()
	elapsed := end.Sub(start)

	rps := float64(totalReqs) / elapsed.Seconds()
	t.Logf("10k-plan benchmark: total=%d ok=%d throttled_429=%d elapsed=%s throughput=%.1f req/s",
		totalReqs, okCount.Load(), throttledCount.Load(), elapsed.Round(time.Millisecond), rps)

	sameBucket := start.UTC().Truncate(time.Minute).Equal(end.UTC().Truncate(time.Minute))
	maxAllowed := int32(planLimit)
	if !sameBucket {
		// Sliding-window decay across a minute boundary refills up to planLimit * elapsed/60.
		maxAllowed += int32(float64(planLimit)*elapsed.Seconds()/60.0) + workers
	}

	if okCount.Load() > maxAllowed {
		t.Fatalf("expected at most %d allowed requests (sameBucket=%v), got %d", maxAllowed, sameBucket, okCount.Load())
	}
	if throttledCount.Load() == 0 {
		t.Fatalf("expected at least 1 throttled (429) request, got 0")
	}
	if sameBucket && throttledCount.Load() < totalReqs-planLimit {
		t.Fatalf("expected at least %d throttled (429) requests, got %d", totalReqs-planLimit, throttledCount.Load())
	}
}
