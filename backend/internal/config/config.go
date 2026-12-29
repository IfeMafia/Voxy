package config

import (
	"os"
	"strings"
)

// Config holds process configuration loaded from the environment.
type Config struct {
	Port           string
	Environment    string
	DatabaseURL    string
	FrontendURL    string
	AllowedOrigins []string
	BachsBaseURL   string
}

func Load() Config {
	frontendURL := envOr("FRONTEND_URL", "http://localhost:3000")
	return Config{
		Port:           envOr("PORT", "8080"),
		Environment:    envOr("APP_ENV", "development"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		FrontendURL:    frontendURL,
		AllowedOrigins: splitCSV(envOr("ALLOWED_ORIGINS", frontendURL)),
		BachsBaseURL:   envOr("BACHS_BASE_URL", "https://api.bachs.io"),
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
