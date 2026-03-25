package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	// Listen address for the proxy.
	ListenAddr string

	// Origin URL to proxy to.
	OriginURL string

	// Shelby S3 Gateway endpoint (e.g. http://localhost:9001).
	// This is the local S3-compatible gateway, NOT the raw Shelby RPC endpoint.
	ShelbyEndpoint string

	// Shelby bucket. This must be the Aptos address bucket used by the
	// configured Shelby S3 Gateway signer. It is NOT an arbitrary bucket name.
	// Example: "0xabc123..."
	ShelbyBucket string

	// Shelby region for S3 client compatibility. Default: "shelbyland".
	ShelbyRegion string

	// S3 Gateway credentials.
	ShelbyKeyID  string
	ShelbySecret string

	// Hotness detection.
	HotThreshold     int
	HotWindowSeconds int

	// Shelby TTL for uploaded objects.
	ShelbyTTLSeconds int

	// Timeouts.
	OriginTimeout time.Duration
	ShelbyTimeout time.Duration

	// Upload worker count.
	UploadWorkers int
}

func Load() (*Config, error) {
	c := &Config{
		ListenAddr:       envOr("LISTEN_ADDR", ":8080"),
		OriginURL:        envOr("ORIGIN_URL", ""),
		ShelbyEndpoint:   envOr("SHELBY_ENDPOINT", ""),
		ShelbyBucket:     envOr("SHELBY_BUCKET", ""),
		ShelbyRegion:     envOr("SHELBY_REGION", "shelbyland"),
		ShelbyKeyID:      envOr("SHELBY_KEY_ID", ""),
		ShelbySecret:     envOr("SHELBY_SECRET", ""),
		HotThreshold:     envOrInt("HOT_THRESHOLD", 10),
		HotWindowSeconds: envOrInt("HOT_WINDOW_SECONDS", 60),
		ShelbyTTLSeconds: envOrInt("SHELBY_TTL_SECONDS", 3600),
		OriginTimeout:    time.Duration(envOrInt("ORIGIN_TIMEOUT_SECONDS", 30)) * time.Second,
		ShelbyTimeout:    time.Duration(envOrInt("SHELBY_TIMEOUT_SECONDS", 10)) * time.Second,
		UploadWorkers:    envOrInt("UPLOAD_WORKERS", 4),
	}

	if err := c.validate(); err != nil {
		return nil, err
	}

	return c, nil
}

func (c *Config) validate() error {
	if c.OriginURL == "" {
		return fmt.Errorf("ORIGIN_URL is required (e.g. http://localhost:9000)")
	}
	if _, err := url.Parse(c.OriginURL); err != nil {
		return fmt.Errorf("ORIGIN_URL is not a valid URL: %w", err)
	}

	if c.ShelbyEndpoint == "" {
		return fmt.Errorf(
			"SHELBY_ENDPOINT is required. Set it to your local Shelby S3 Gateway " +
				"(e.g. http://localhost:9001). This is the S3-compatible gateway, " +
				"not the raw Shelby RPC endpoint")
	}
	parsed, err := url.Parse(c.ShelbyEndpoint)
	if err != nil {
		return fmt.Errorf("SHELBY_ENDPOINT is not a valid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf(
			"SHELBY_ENDPOINT must start with http:// or https:// (got %q). "+
				"This should be your local Shelby S3 Gateway address", c.ShelbyEndpoint)
	}
	if parsed.Host == "" {
		return fmt.Errorf("SHELBY_ENDPOINT has no host (got %q)", c.ShelbyEndpoint)
	}

	if c.ShelbyBucket == "" {
		return fmt.Errorf(
			"SHELBY_BUCKET is required. Set it to the Aptos address bucket used by " +
				"your Shelby S3 Gateway signer (e.g. 0xabc123...). " +
				"This is NOT an arbitrary bucket name")
	}
	// Warn on obviously wrong bucket values. Not a hard error because we
	// cannot enumerate all valid Aptos address formats here.
	lower := strings.ToLower(c.ShelbyBucket)
	if lower == "burstcache" || lower == "default" || lower == "test" || lower == "bucket" {
		return fmt.Errorf(
			"SHELBY_BUCKET=%q looks like a placeholder, not an Aptos address. "+
				"Set it to the Aptos address bucket used by your Shelby S3 Gateway signer", c.ShelbyBucket)
	}

	if c.HotThreshold < 1 {
		return fmt.Errorf("HOT_THRESHOLD must be >= 1 (got %d)", c.HotThreshold)
	}
	if c.HotWindowSeconds < 1 {
		return fmt.Errorf("HOT_WINDOW_SECONDS must be >= 1 (got %d)", c.HotWindowSeconds)
	}
	if c.ShelbyTTLSeconds < 1 {
		return fmt.Errorf("SHELBY_TTL_SECONDS must be >= 1 (got %d)", c.ShelbyTTLSeconds)
	}

	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envOrInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
