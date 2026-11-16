package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"

	"github.com/shipperizer/e2b/internal/auth"
	"github.com/shipperizer/e2b/internal/config"
	apitransport "github.com/shipperizer/e2b/internal/http"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	redisClient := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddr,
		Password:     cfg.RedisPassword,
		DialTimeout:  cfg.RedisTimeout,
		ReadTimeout:  cfg.RedisTimeout,
		WriteTimeout: cfg.RedisTimeout,
	})
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			log.Error("failed to close redis client", "error", closeErr)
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

	metricsHandler, err := apitransport.NewMetricsHandler()
	if err != nil {
		return fmt.Errorf("failed to initialize metrics handler: %v", err)
	}

	router := apitransport.NewRouter(apitransport.RouterDeps{
		Logger:         log,
		RedisTimeout:   cfg.RedisTimeout,
		MetricsHandler: metricsHandler,
		Readiness: apitransport.ReadinessFunc(func(checkCtx context.Context) error {
			return redisClient.Ping(checkCtx).Err()
		}),
		Auth: &apitransport.AuthRoutes{
			Login:      authHandler.Login,
			Callback:   authHandler.Callback,
			Me:         auth.Me,
			Middleware: auth.BearerAuth(validator, log),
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

	errCh := make(chan error, 1)
	go func() {
		log.Info("starting api server", "addr", cfg.ListenAddr)
		if listenErr := srv.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			errCh <- listenErr
			return
		}
		errCh <- nil
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-ctx.Done():
		log.Info("shutting down api server")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
		return fmt.Errorf("failed to gracefully shut down server: %v", shutdownErr)
	}

	return <-errCh
}
