//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/fmolinar/arium/backend/internal/admin"
	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/database"
	"github.com/fmolinar/arium/backend/internal/forum"
	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/server"
	"github.com/fmolinar/arium/backend/internal/user"
)

var (
	testServer  *httptest.Server
	mailbox     = newMailbox()    // captures account email
	humanCheck  = fakeTurnstile{} // rejects the answer "bot", accepts any other
	newsService *news.Service     // for seeding articles
	userService *user.Service     // for creating admins
	// ingestService writes to a database of its own, so Ingest tests don't
	// change what the API lists.
	ingestService *news.Service
)

// TestMain spins up the real HTTP server against a MongoDB instance reachable
// at TEST_MONGO_URI (default: mongodb://localhost:27017), using a throwaway
// database that is dropped once the suite finishes.
func TestMain(m *testing.M) {
	mongoURI := os.Getenv("TEST_MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}

	cfg := config.Config{
		Address:       ":0",
		FrontendURL:   "http://localhost:3000",
		MongoURI:      mongoURI,
		MongoDatabase: fmt.Sprintf("arium_integration_%d", time.Now().UnixNano()),
		JWTSecret:     "integration-test-secret",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := database.Connect(ctx, cfg.MongoURI, tracenoop.NewTracerProvider())
	if err != nil {
		fmt.Fprintf(os.Stderr, "integration tests require a reachable MongoDB (set TEST_MONGO_URI): %v\n", err)
		os.Exit(1)
	}

	userRepo := user.NewRepository(client.Database(cfg.MongoDatabase))
	if err := userRepo.EnsureIndexes(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ensure indexes: %v\n", err)
		os.Exit(1)
	}

	userTokens := user.NewTokenStore(client.Database(cfg.MongoDatabase))
	if err := userTokens.EnsureIndexes(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ensure indexes: %v\n", err)
		os.Exit(1)
	}

	userService = user.NewService(userRepo, userTokens, cfg, mailbox, humanCheck)
	userHandler := user.NewHandler(userService)

	adminService, err := admin.NewService(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "admin service: %v\n", err)
		os.Exit(1)
	}
	adminHandler := admin.NewHandler(adminService, userService)

	newsRepo := news.NewRepository(client.Database(cfg.MongoDatabase))
	if err := newsRepo.EnsureIndexes(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ensure indexes: %v\n", err)
		os.Exit(1)
	}

	newsService = news.NewService(newsRepo)

	ingestDB := cfg.MongoDatabase + "_ingest"
	ingestRepo := news.NewRepository(client.Database(ingestDB))
	if err := ingestRepo.EnsureIndexes(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ensure indexes: %v\n", err)
		os.Exit(1)
	}
	ingestService = news.NewService(ingestRepo)

	forumRepo := forum.NewRepository(client.Database(cfg.MongoDatabase))
	if err := forumRepo.EnsureIndexes(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ensure indexes: %v\n", err)
		os.Exit(1)
	}

	forumService, err := forum.NewService(forumRepo, userService, newsService, noop.NewMeterProvider().Meter("test"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "forum service: %v\n", err)
		os.Exit(1)
	}

	app := server.New(cfg, client, noop.NewMeterProvider().Meter("test"), tracenoop.NewTracerProvider(), userHandler, news.NewHandler(newsService), adminHandler, forum.NewHandler(forumService))
	testServer = httptest.NewServer(app.Handler())

	code := m.Run()

	testServer.Close()

	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	_ = client.Database(cfg.MongoDatabase).Drop(cleanupCtx)
	_ = client.Database(ingestDB).Drop(cleanupCtx)
	_ = client.Disconnect(cleanupCtx)
	cleanupCancel()

	os.Exit(code)
}
