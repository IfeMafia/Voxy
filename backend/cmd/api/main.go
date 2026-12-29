package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/ifemafia/voxy/backend/internal/auth"
	"github.com/ifemafia/voxy/backend/internal/businesses"
	"github.com/ifemafia/voxy/backend/internal/catalog"
	"github.com/ifemafia/voxy/backend/internal/config"
	"github.com/ifemafia/voxy/backend/internal/httpapi"
	"github.com/ifemafia/voxy/backend/internal/store"
	"github.com/ifemafia/voxy/backend/internal/uploads"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	if cfg.JWTSecret == "" {
		slog.Warn("JWT_SECRET not set; using development-only secret")
	}

	deps := httpapi.Dependencies{UploadMaxBytes: cfg.UploadMaxBytes, Uploads: uploads.NotConfigured{}}
	if cfg.CloudinaryURL != "" {
		cloudinary, err := uploads.ParseCloudinaryURL(cfg.CloudinaryURL)
		if err != nil {
			slog.Error("invalid CLOUDINARY_URL")
			os.Exit(1)
		}
		deps.Uploads = cloudinary
	}

	if cfg.DatabaseURL == "" {
		slog.Warn("DATABASE_URL not set; Sprint 1 module routes will return 503")
	} else {
		db, err := sql.Open("pgx", cfg.DatabaseURL)
		if err != nil {
			slog.Error("database open failed", "error", err)
			os.Exit(1)
		}
		defer db.Close()
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(5)
		db.SetConnMaxLifetime(30 * time.Minute)
		pingCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := db.PingContext(pingCtx); err != nil {
			cancel()
			slog.Error("database ping failed", "error", err)
			os.Exit(1)
		}
		cancel()

		postgres := store.NewPostgres(db)
		var mailer auth.Mailer = auth.LogMailer{}
		if cfg.SMTPHost != "" && cfg.MailFrom != "" {
			mailer = auth.SMTPMailer{
				Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername,
				Password: cfg.SMTPPassword, From: cfg.MailFrom,
			}
		} else {
			slog.Warn("SMTP not configured; OTP codes will not be emailed")
		}
		deps.Auth = &auth.Service{
			Store: postgres, Secret: cfg.EffectiveJWTSecret(), Issuer: cfg.JWTIssuer,
			TTL: cfg.AccessTokenTTL, Mailer: mailer,
		}
		deps.Businesses = &businesses.Service{Store: postgres}
		deps.Catalog = &catalog.Service{Store: postgres}
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewRouterWithDeps(cfg, deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("voxy backend listening", "port", cfg.Port, "environment", cfg.Environment)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
}
