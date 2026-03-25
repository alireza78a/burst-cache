package config

import (
	"os"
	"strings"
	"testing"
)

// setEnv sets env vars for a test and cleans them up afterward.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

// clearShelbyEnv ensures no Shelby env vars leak between tests.
func clearShelbyEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"LISTEN_ADDR", "ORIGIN_URL", "SHELBY_ENDPOINT", "SHELBY_BUCKET",
		"SHELBY_REGION", "SHELBY_KEY_ID", "SHELBY_SECRET",
		"HOT_THRESHOLD", "HOT_WINDOW_SECONDS", "SHELBY_TTL_SECONDS",
		"ORIGIN_TIMEOUT_SECONDS", "SHELBY_TIMEOUT_SECONDS", "UPLOAD_WORKERS",
	} {
		os.Unsetenv(k)
	}
}

func validEnv() map[string]string {
	return map[string]string{
		"ORIGIN_URL":      "http://localhost:9000",
		"SHELBY_ENDPOINT": "http://localhost:9001",
		"SHELBY_BUCKET":   "0xdeadbeef1234567890",
	}
}

func TestLoadValid(t *testing.T) {
	clearShelbyEnv(t)
	setEnv(t, validEnv())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if cfg.ShelbyRegion != "shelbyland" {
		t.Fatalf("expected region shelbyland, got %q", cfg.ShelbyRegion)
	}
	if cfg.ShelbyBucket != "0xdeadbeef1234567890" {
		t.Fatalf("expected bucket 0xdeadbeef1234567890, got %q", cfg.ShelbyBucket)
	}
}

func TestMissingOriginURL(t *testing.T) {
	clearShelbyEnv(t)
	setEnv(t, map[string]string{
		"SHELBY_ENDPOINT": "http://localhost:9001",
		"SHELBY_BUCKET":   "0xdeadbeef",
	})

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing ORIGIN_URL")
	}
	if !strings.Contains(err.Error(), "ORIGIN_URL") {
		t.Fatalf("error should mention ORIGIN_URL: %v", err)
	}
}

func TestMissingShelbyEndpoint(t *testing.T) {
	clearShelbyEnv(t)
	setEnv(t, map[string]string{
		"ORIGIN_URL":    "http://localhost:9000",
		"SHELBY_BUCKET": "0xdeadbeef",
	})

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing SHELBY_ENDPOINT")
	}
	if !strings.Contains(err.Error(), "SHELBY_ENDPOINT") {
		t.Fatalf("error should mention SHELBY_ENDPOINT: %v", err)
	}
}

func TestMissingShelbyBucket(t *testing.T) {
	clearShelbyEnv(t)
	setEnv(t, map[string]string{
		"ORIGIN_URL":      "http://localhost:9000",
		"SHELBY_ENDPOINT": "http://localhost:9001",
	})

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing SHELBY_BUCKET")
	}
	if !strings.Contains(err.Error(), "SHELBY_BUCKET") {
		t.Fatalf("error should mention SHELBY_BUCKET: %v", err)
	}
}

func TestPlaceholderBucketRejected(t *testing.T) {
	clearShelbyEnv(t)
	for _, bad := range []string{"burstcache", "default", "test", "bucket"} {
		setEnv(t, map[string]string{
			"ORIGIN_URL":      "http://localhost:9000",
			"SHELBY_ENDPOINT": "http://localhost:9001",
			"SHELBY_BUCKET":   bad,
		})
		_, err := Load()
		if err == nil {
			t.Fatalf("expected error for placeholder bucket %q", bad)
		}
		if !strings.Contains(err.Error(), "placeholder") {
			t.Fatalf("error should mention placeholder for bucket %q: %v", bad, err)
		}
	}
}

func TestMalformedShelbyEndpoint(t *testing.T) {
	clearShelbyEnv(t)
	for _, bad := range []string{"not-a-url", "ftp://localhost:9001", "://missing-scheme"} {
		setEnv(t, map[string]string{
			"ORIGIN_URL":      "http://localhost:9000",
			"SHELBY_ENDPOINT": bad,
			"SHELBY_BUCKET":   "0xdeadbeef",
		})
		_, err := Load()
		if err == nil {
			t.Fatalf("expected error for bad SHELBY_ENDPOINT %q", bad)
		}
	}
}

func TestShelbyRegionDefault(t *testing.T) {
	clearShelbyEnv(t)
	setEnv(t, validEnv())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ShelbyRegion != "shelbyland" {
		t.Fatalf("expected default region shelbyland, got %q", cfg.ShelbyRegion)
	}
}

func TestShelbyRegionOverride(t *testing.T) {
	clearShelbyEnv(t)
	env := validEnv()
	env["SHELBY_REGION"] = "custom-region"
	setEnv(t, env)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ShelbyRegion != "custom-region" {
		t.Fatalf("expected custom-region, got %q", cfg.ShelbyRegion)
	}
}
