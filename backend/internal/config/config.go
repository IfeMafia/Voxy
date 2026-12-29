package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds process configuration loaded from the environment.
type Config struct {
	Port           string
	Environment    string
	DatabaseURL    string
	FrontendURL    string
	AllowedOrigins []string
	BachsBaseURL   string

	JWTSecret      string
	JWTIssuer      string
	AccessTokenTTL time.Duration

	CloudinaryURL  string
	UploadMaxBytes int64

	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	MailFrom     string
}

func Load() Config {
	frontendURL := envOr("FRONTEND_URL", "http://localhost:3000")
	ttlHours, _ := strconv.Atoi(envOr("ACCESS_TOKEN_TTL_HOURS", "24"))
	if ttlHours <= 0 {
		ttlHours = 24
	}
	uploadMB, _ := strconv.ParseInt(envOr("UPLOAD_MAX_MB", "5"), 10, 64)
	if uploadMB <= 0 {
		uploadMB = 5
	}
	return Config{
		Port:           envOr("PORT", "8080"),
		Environment:    envOr("APP_ENV", "development"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		FrontendURL:    frontendURL,
		AllowedOrigins: splitCSV(envOr("ALLOWED_ORIGINS", frontendURL)),
		BachsBaseURL:   envOr("BACHS_BASE_URL", "https://api.bachs.io"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		JWTIssuer:      envOr("JWT_ISSUER", "voxy"),
		AccessTokenTTL: time.Duration(ttlHours) * time.Hour,
		CloudinaryURL:  os.Getenv("CLOUDINARY_URL"),
		UploadMaxBytes: uploadMB << 20,
		SMTPHost:       os.Getenv("SMTP_HOST"),
		SMTPPort:       envOr("SMTP_PORT", "587"),
		SMTPUsername:   os.Getenv("SMTP_USERNAME"),
		SMTPPassword:   os.Getenv("SMTP_PASSWORD"),
		MailFrom:       os.Getenv("MAIL_FROM"),
	}
}

// Validate fails startup on unsafe production configuration instead of
// silently falling back to a known secret or a missing database.
func (c Config) Validate() error {
	if c.Environment != "production" {
		return nil
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return fmt.Errorf("DATABASE_URL is required in production")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters in production")
	}
	return nil
}

// EffectiveJWTSecret returns the configured secret, or a clearly labelled
// development-only value outside production (Validate blocks that in prod).
func (c Config) EffectiveJWTSecret() string {
	if c.JWTSecret != "" {
		return c.JWTSecret
	}
	return "voxy-dev-only-secret-do-not-use-in-production"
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
