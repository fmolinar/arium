// Command seed replaces a database's contents with mock data (internal/seed):
// accounts, news articles and forum posts. PR previews run it on every
// deploy; it's also handy for local development:
//
//	go run ./cmd/seed -reset
//	docker compose -f compose.preview.yaml -p arium-pr-<n> run --rm seed
//
// -reset is required because it drops the whole database first. It refuses
// mongodb+srv:// URIs (Atlas, so production) unless -allow-remote is given.
// MONGO_URI and MONGO_DB select the database, as for the API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	"github.com/fmolinar/arium/backend/internal/database"
	"github.com/fmolinar/arium/backend/internal/seed"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	mongoURI := flag.String("mongo-uri", getEnv("MONGO_URI", "mongodb://localhost:27017/arium"), "MongoDB connection string (env MONGO_URI)")
	mongoDB := flag.String("mongo-db", getEnv("MONGO_DB", "arium"), "MongoDB database (env MONGO_DB)")
	reset := flag.Bool("reset", false, "drop the database before seeding it (required)")
	allowRemote := flag.Bool("allow-remote", false, "allow a mongodb+srv:// URI")
	flag.Parse()

	if !*reset {
		flag.Usage()
		return errors.New("-reset is required: seeding drops the whole database first")
	}
	if strings.HasPrefix(*mongoURI, "mongodb+srv://") && !*allowRemote {
		return errors.New("refusing a mongodb+srv:// URI (production?); pass -allow-remote if you mean it")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := database.Connect(ctx, *mongoURI, noop.NewTracerProvider())
	if err != nil {
		return fmt.Errorf("connect to MongoDB: %w", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	db := client.Database(*mongoDB)
	if err := db.Drop(ctx); err != nil {
		return fmt.Errorf("drop %s: %w", *mongoDB, err)
	}

	sum, err := seed.Run(ctx, db, time.Now().UTC())
	if err != nil {
		return err
	}

	fmt.Printf("seeded %s with mock data: %s\n", *mongoDB, sum)
	for _, a := range seed.Accounts {
		note := a.Role
		if !a.Verified {
			note += ", unverified"
		}
		fmt.Printf("  %-22s %s (%s)\n", a.Email, seed.Password, note)
	}

	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
