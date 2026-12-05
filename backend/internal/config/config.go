package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	AppEnv              string
	ServerPort          string
	DatabaseURL         string
	RedisURL            string
	JWTSecret           string
	MasterEncryptionKey []byte
	CookieSecure        bool
	FinnhubAPIKey       string
}

// Load parses environment variables and validates mandatory security constraints.
func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:        getEnv("APP_ENV", "development"),
		ServerPort:    getEnv("SERVER_PORT", "8080"),
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"),
		RedisURL:      getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:     getEnv("JWT_SECRET", "dev-only-jwt-secret-change-me-32-chars"),
		CookieSecure:  getEnvBool("COOKIE_SECURE", false),
		FinnhubAPIKey: os.Getenv("FINNHUB_API_KEY"),
	}

	rawKey := getEnv("MASTER_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef")
	keyBytes, err := parseAES256Key(rawKey)
	if err != nil {
		return nil, fmt.Errorf("invalid MASTER_ENCRYPTION_KEY: %w", err)
	}
	cfg.MasterEncryptionKey = keyBytes

	if cfg.AppEnv == "production" {
		if len(cfg.JWTSecret) < 32 || strings.Contains(cfg.JWTSecret, "change-me") {
			return nil, fmt.Errorf("JWT_SECRET must be a strong random secret (>= 32 chars) in production")
		}
	}

	return cfg, nil
}

// parseAES256Key accepts either a 32-byte raw string or a 64-char hex string.
func parseAES256Key(raw string) ([]byte, error) {
	if len(raw) == 32 {
		return []byte(raw), nil
	}
	if len(raw) == 64 {
		decoded, err := hex.DecodeString(raw)
		if err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	return nil, fmt.Errorf("must be 32 raw bytes or 64 hex characters (got len=%d)", len(raw))
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
