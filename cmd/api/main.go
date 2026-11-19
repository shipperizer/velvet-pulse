package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/oauth2"

	"github.com/shipperizer/velvet-pulse/internal/auth"
	"github.com/shipperizer/velvet-pulse/internal/config"
	apitransport "github.com/shipperizer/velvet-pulse/internal/http"
	"github.com/shipperizer/velvet-pulse/internal/ratelimit"
	"github.com/shipperizer/velvet-pulse/internal/storage/postgres"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	log, err := newLogger(cfg.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = log.Sync() }()

	if err := run(cfg, log); err != nil {
		log.Error("server exited with error", zap.Error(err))
		os.Exit(1)
	}
}

func newLogger(levelStr string) (*zap.Logger, error) {
	lvl, err := zapcore.ParseLevel(levelStr)
	if err != nil {
		return nil, fmt.Errorf("invalid log level %q: %v", levelStr, err)
	}
	zapCfg := zap.NewProductionConfig()
	zapCfg.Encoding = "json"
	zapCfg.Level = zap.NewAtomicLevelAt(lvl)
	return zapCfg.Build()
}

func run(cfg config.Config, log *zap.Logger) error {

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbCtx, dbCancel := context.WithTimeout(ctx, 10*time.Second)
	pgPool, err := pgxpool.New(dbCtx, cfg.DatabaseURL)
	dbCancel()
	if err != nil {
		return fmt.Errorf("failed to create postgres pool: %v", err)
	}
	defer pgPool.Close()

	redisClient := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddr,
		Password:     cfg.RedisPassword,
		DialTimeout:  cfg.RedisTimeout,
		ReadTimeout:  cfg.RedisTimeout,
		WriteTimeout: cfg.RedisTimeout,
	})
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			log.Error("failed to close redis client", zap.Error(closeErr))
		}
	}()

	httpClient := &http.Client{Timeout: cfg.RequestTimeout}

	oauthCfg := &oauth2.Config{
		ClientID:     cfg.OAuthClientID,
		ClientSecret: cfg.OAuthClientSecret,
		RedirectURL:  cfg.OAuthRedirectURL,
		Scopes:       []string{"openid", "offline"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  cfg.HydraPublicURL + "/oauth2/auth",
			TokenURL: cfg.HydraInternalURL + "/oauth2/token",
		},
	}

	stateStore := auth.NewRedisStateStore(redisClient, cfg.RedisTimeout)
	exchanger := auth.NewOAuthExchanger(oauthCfg, httpClient, cfg.RequestTimeout)
	authHandler := auth.NewHandler(stateStore, exchanger, cfg.CookieSecure, log)

	jwksURL := cfg.HydraInternalURL + "/.well-known/jwks.json"
	validator, err := auth.NewJWKSValidator(ctx, jwksURL, cfg.HydraPublicURL, httpClient, cfg.RequestTimeout)
	if err != nil {
		return fmt.Errorf("failed to initialize jwks validator: %v", err)
	}

	repo := postgres.NewRepository(pgPool, cfg.DBTimeout, cfg.PlanQuotas)
	userCache := auth.NewRedisUserCache(redisClient, repo, cfg.RedisTimeout, log)
	membershipCache := auth.NewRedisMembershipCache(redisClient, repo, cfg.RedisTimeout, log)
	planCache := auth.NewRedisPlanCache(redisClient, repo, cfg.RedisTimeout, log)
	limiter := ratelimit.NewSlidingWindowLimiter(redisClient, cfg.RedisTimeout)

	metricsBundle, err := apitransport.NewMetricsBundle()
	if err != nil {
		return fmt.Errorf("failed to initialize metrics handler: %v", err)
	}

	bearerMW := auth.BearerAuth(validator, log)

	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger:            log,
		RedisTimeout:      cfg.RedisTimeout,
		MetricsHandler:    metricsBundle.Handler,
		MetricsMiddleware: metricsBundle.Middleware,
		Readiness: apitransport.ReadinessFunc(func(checkCtx context.Context) error {
			if err := redisClient.Ping(checkCtx).Err(); err != nil {
				return fmt.Errorf("redis ping failed: %v", err)
			}
			if err := pgPool.Ping(checkCtx); err != nil {
				return fmt.Errorf("postgres ping failed: %v", err)
			}
			return nil
		}),
		Auth: &apitransport.AuthRoutes{
			Login:      authHandler.Login,
			Callback:   authHandler.Callback,
			Me:         auth.Me,
			Middleware: bearerMW,
		},
		V1: &apitransport.V1Routes{
			BearerAuth:       bearerMW,
			ProvisionUser:    auth.ProvisionUser(userCache, log),
			UserRateLimit:    ratelimit.UserEndpointMiddleware(limiter, cfg.UserRateLimit, log),
			ProjectRateLimit: ratelimit.ProjectPlanMiddleware(limiter, planCache, cfg.UserRateLimit, cfg.ProjectRateLimit, log),
			RequireMember:    auth.RequireProjectMember(membershipCache, log),
			Projects:         apitransport.NewProjectHandler(repo, membershipCache, log, planCache),
			Sandboxes:        apitransport.NewSandboxHandler(repo, log),
			Plans:            apitransport.NewPlanHandler(repo, log),
		},
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %v", cfg.ListenAddr, err)
	}
	log.Info("starting api server", zap.String("addr", ln.Addr().String()))
	return serveUntilShutdown(ctx, srv, ln, cfg.ShutdownTimeout, func() {
		log.Info("shutting down api server")
	})
}

func serveUntilShutdown(ctx context.Context, srv *http.Server, ln net.Listener, shutdownTimeout time.Duration, onShutdown func()) error {
	errCh := make(chan error, 1)
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-ctx.Done():
		if onShutdown != nil {
			onShutdown()
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
		return fmt.Errorf("failed to gracefully shut down server: %v", shutdownErr)
	}

	return <-errCh
}
