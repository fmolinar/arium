package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/fmolinar/arium/backend/internal/admin"
	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/database"
	"github.com/fmolinar/arium/backend/internal/email"
	"github.com/fmolinar/arium/backend/internal/forum"
	"github.com/fmolinar/arium/backend/internal/logging"
	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/server"
	"github.com/fmolinar/arium/backend/internal/telemetry"
	"github.com/fmolinar/arium/backend/internal/turnstile"
	"github.com/fmolinar/arium/backend/internal/user"
)

func main() {
	logging.Setup("arium-api")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	metrics, err := telemetry.NewMetrics("arium-api")
	if err != nil {
		logging.Fatal("set up metrics", "error", err)
	}

	defer func() {
		if err := metrics.Shutdown(context.Background()); err != nil {
			slog.Error("shut down metrics", "error", err)
		}
	}()

	if cfg.MetricsAddress != "" {
		metrics.Serve(ctx, cfg.MetricsAddress)
	}

	tracing, err := telemetry.NewTracing(ctx, "arium-api")
	if err != nil {
		logging.Fatal("set up tracing", "error", err)
	}

	// Deferred after the database's Disconnect, so it runs later and flushes
	// the spans of the last requests and commands.
	defer func() {
		if err := tracing.Shutdown(context.Background()); err != nil {
			slog.Error("shut down tracing", "error", err)
		}
	}()

	db, err := database.Connect(ctx, cfg.MongoURI, tracing.Provider())
	if err != nil {
		logging.Fatal("connect to MongoDB", "error", err)
	}

	defer func() {
		if err := db.Disconnect(context.Background()); err != nil {
			slog.Error("disconnect MongoDB", "error", err)
		}
	}()

	userRepo := user.NewRepository(db.Database(cfg.MongoDatabase))
	if err := userRepo.EnsureIndexes(ctx); err != nil {
		logging.Fatal("ensure user indexes", "error", err)
	}

	userTokens := user.NewTokenStore(db.Database(cfg.MongoDatabase))
	if err := userTokens.EnsureIndexes(ctx); err != nil {
		logging.Fatal("ensure user token indexes", "error", err)
	}

	if cfg.ResendAPIKey == "" {
		slog.Warn("RESEND_API_KEY is unset: account emails are logged, not sent")
	}
	if cfg.TurnstileSecretKey == "" {
		slog.Warn("TURNSTILE_SECRET_KEY is unset: sign-up has no bot check")
	}

	userService := user.NewService(userRepo, userTokens, cfg,
		email.New(cfg.ResendAPIKey, cfg.EmailFrom), turnstile.New(cfg.TurnstileSecretKey, cfg.TurnstileHostnames()))
	userHandler := user.NewHandler(userService)

	adminService, err := admin.NewService(cfg)
	if err != nil {
		logging.Fatal("set up admin overview", "error", err)
	}

	adminHandler := admin.NewHandler(adminService, userService)

	newsRepo := news.NewRepository(db.Database(cfg.MongoDatabase))
	if err := newsRepo.EnsureIndexes(ctx); err != nil {
		logging.Fatal("ensure news indexes", "error", err)
	}

	newsService := news.NewService(newsRepo)
	newsHandler := news.NewHandler(newsService)

	forumRepo := forum.NewRepository(db.Database(cfg.MongoDatabase))
	if err := forumRepo.EnsureIndexes(ctx); err != nil {
		logging.Fatal("ensure forum indexes", "error", err)
	}

	forumService, err := forum.NewService(forumRepo, userService, newsService,
		metrics.Meter("github.com/fmolinar/arium/backend/internal/forum"))
	if err != nil {
		logging.Fatal("set up forum", "error", err)
	}

	forumHandler := forum.NewHandler(forumService)

	app := server.New(cfg, db, metrics.Meter("github.com/fmolinar/arium/backend/internal/server"), tracing.Provider(),
		userHandler, newsHandler, adminHandler, forumHandler)

	go func() {
		slog.Info("API listening", "address", cfg.Address)

		if err := app.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.Fatal("serve API", "error", err)
		}
	}()

	<-ctx.Done()
	stop()

	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := app.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown", "error", err)
	}
}
