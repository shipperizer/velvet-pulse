// internal/config/config_property_test.go
package config

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/quick"
	"time"
)

func TestGetOrDefault_Quick(t *testing.T) {
	f := func(v string) bool {
		getenv := func(key string) string { return v }
		got := getOrDefault(getenv, "K", "fallback")
		want := "fallback"
		if strings.TrimSpace(v) != "" {
			want = strings.TrimSpace(v)
		}
		return got == want
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestParseBool_Quick(t *testing.T) {
	f := func(raw string) bool {
		getenv := func(key string) string { return raw }
		got, err := parseBool(getenv, "K", true)
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return err == nil && got == true
		}
		b, perr := strconv.ParseBool(trimmed)
		if perr != nil {
			return err != nil
		}
		return err == nil && got == b
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

func TestParseDuration_Quick(t *testing.T) {
	f := func(raw string) bool {
		getenv := func(key string) string { return raw }
		got, err := parseDuration(getenv, "K", 5*time.Second)
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return err == nil && got == 5*time.Second
		}
		d, perr := time.ParseDuration(trimmed)
		if perr != nil || d <= 0 {
			return err != nil
		}
		return err == nil && got == d
	}
	if err := quick.Check(f, nil); err != nil {
		t.Fatal(err)
	}
}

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
