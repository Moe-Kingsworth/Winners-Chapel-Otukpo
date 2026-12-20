// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contains all runtime settings for the church website server.
type Config struct {
	Addr                   string
	DatabaseURL            string
	AppEnv                 string
	WebDir                 string
	AdminDir               string
	UploadDir              string
	SupabaseURL            string
	SupabaseServiceRoleKey string
	SupabaseStorageBucket  string
	SessionSecure          bool
	SessionTTL             time.Duration
	MaxUploadBytes         int64
	MaxImportBytes         int64
	ReadHeaderTimeout      time.Duration
}

// Load reads configuration from environment variables. Only DATABASE_URL is
// required; sensible defaults are provided for local development.
func Load() (Config, error) {
	port := envOr("PORT", "8080")
	addr := envOr("ADDR", ":"+strings.TrimPrefix(port, ":"))
	maxMB, err := envInt64("MAX_UPLOAD_MB", 10)
	if err != nil {
		return Config{}, err
	}
	maxImportMB, err := envInt64("MAX_IMPORT_MB", 5)
	if err != nil {
		return Config{}, err
	}
	ttlHours, err := envInt64("SESSION_TTL_HOURS", 12)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Addr:                   addr,
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		AppEnv:                 envOr("APP_ENV", "development"),
		WebDir:                 envOr("WEB_DIR", "web"),
		AdminDir:               envOr("ADMIN_DIR", "admin"),
		UploadDir:              envOr("UPLOAD_DIR", "data/uploads"),
		SupabaseURL:            envOr("SUPABASE_URL", ""),
		SupabaseServiceRoleKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		SupabaseStorageBucket:  envOr("SUPABASE_STORAGE_BUCKET", "church-media"),
		SessionSecure:          envBool("SESSION_SECURE", false),
		SessionTTL:             time.Duration(ttlHours) * time.Hour,
		MaxUploadBytes:         maxMB * 1024 * 1024,
		MaxImportBytes:         maxImportMB * 1024 * 1024,
		ReadHeaderTimeout:      10 * time.Second,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt64(key string, fallback int64) (int64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}
