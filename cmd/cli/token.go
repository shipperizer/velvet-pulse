package main

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
	"github.com/spf13/cobra"

	"github.com/shipperizer/velvet-pulse/internal/config"
)

func newTokenCmd(getenv func(string) string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Issue development JWTs",
	}

	cmd.AddCommand(newTokenIssueCmd(getenv))
	return cmd
}

func newTokenIssueCmd(getenv func(string) string) *cobra.Command {
	var (
		subject string
		issuer  string
		ttl     time.Duration
		dev     bool
	)

	cmd := &cobra.Command{
		Use:   "issue",
		Short: "Issue a signed RS256 JWT for local development and testing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !dev {
				return errors.New("cannot issue token: --dev flag is required for development token issuance")
			}

			sub := strings.TrimSpace(subject)
			if sub == "" {
				return errors.New("invalid subject: --subject must be non-empty")
			}
			if ttl <= 0 {
				return errors.New("invalid ttl: --ttl must be positive")
			}

			cfg, err := checkDevEnvironment(getenv)
			if err != nil {
				return err
			}

			iss := strings.TrimSpace(issuer)
			if iss == "" {
				iss = cfg.HydraPublicURL
			}

			signed, err := issueDevToken(iss, sub, ttl)
			if err != nil {
				return fmt.Errorf("failed to issue token: %v", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", signed)
			return nil
		},
	}

	cmd.Flags().StringVar(&subject, "subject", "", "JWT subject (sub) claim")
	cmd.Flags().StringVar(&issuer, "issuer", "", "JWT issuer (iss) claim (defaults to HYDRA_PUBLIC_URL)")
	cmd.Flags().DurationVar(&ttl, "ttl", time.Hour, "Token lifetime")
	cmd.Flags().BoolVar(&dev, "dev", false, "Acknowledge development-only token issuance")

	return cmd
}

func checkDevEnvironment(getenv func(string) string) (config.Config, error) {
	for _, key := range []string{"APP_ENV", "ENV", "GO_ENV"} {
		val := strings.ToLower(strings.TrimSpace(getenv(key)))
		if val == "production" || val == "prod" {
			return config.Config{}, fmt.Errorf("cannot issue development token in production environment (%s=%s)", key, val)
		}
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to load configuration: %v", err)
	}
	if cfg.CookieSecure {
		return config.Config{}, errors.New("cannot issue development token when COOKIE_SECURE=true")
	}

	return cfg, nil
}

func issueDevToken(issuer, subject string, ttl time.Duration) (string, error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", fmt.Errorf("failed to generate RSA key: %v", err)
	}

	now := time.Now().UTC()
	tok, err := jwt.NewBuilder().
		Issuer(issuer).
		Subject(subject).
		IssuedAt(now).
		Expiration(now.Add(ttl)).
		Build()
	if err != nil {
		return "", fmt.Errorf("failed to build jwt: %v", err)
	}

	signingKey, err := jwk.FromRaw(privKey)
	if err != nil {
		return "", fmt.Errorf("failed to wrap signing key: %v", err)
	}
	if err := signingKey.Set(jwk.KeyIDKey, "dev-key-1"); err != nil {
		return "", fmt.Errorf("failed to set key id: %v", err)
	}

	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, signingKey))
	if err != nil {
		return "", fmt.Errorf("failed to sign jwt: %v", err)
	}
	return string(signed), nil
}
