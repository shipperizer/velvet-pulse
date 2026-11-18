// internal/config/config_property_test.go
package config

import (
	"net/url"
	"strings"
	"testing"
	"testing/quick"

	"go.uber.org/zap/zapcore"
)

func TestValidateURL_Quick(t *testing.T) {
	f := func(raw string) bool {
		err := validateURL("K", raw)
		u, perr := url.ParseRequestURI(raw)
		ok := perr == nil && u != nil && u.Scheme != "" && u.Host != ""
		if ok {
			return err == nil
		}
		return err != nil
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLoadFromEnv_LogLevel_Quick(t *testing.T) {
	f := func(raw string) bool {
		if strings.ContainsRune(raw, '\x00') {
			return true
		}
		t.Setenv("LOG_LEVEL", raw)
		cfg, err := LoadFromEnv()
		trimmed := strings.ToLower(strings.TrimSpace(raw))
		if trimmed == "" {
			return err == nil && cfg.LogLevel == "info"
		}
		_, perr := zapcore.ParseLevel(trimmed)
		if perr != nil {
			return err != nil
		}
		return err == nil && cfg.LogLevel == trimmed
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}
