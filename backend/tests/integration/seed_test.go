//go:build integration

package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/fmolinar/arium/backend/internal/database"
	"github.com/fmolinar/arium/backend/internal/seed"
)

// TestSeed runs the preview seed against a database of its own and checks
// the result through the services, so a schema change that breaks the mock
// data fails here rather than in a PR preview.
func TestSeed(t *testing.T) {
	mongoURI := os.Getenv("TEST_MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	client, err := database.Connect(ctx, mongoURI, tracenoop.NewTracerProvider())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	db := client.Database(fmt.Sprintf("arium_seed_%d", time.Now().UnixNano()))
	defer func() { _ = db.Drop(context.Background()) }()

	sum, err := seed.Run(ctx, db, time.Now().UTC())
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if sum.Users != len(seed.Accounts) || sum.Articles == 0 || sum.Threads == 0 || sum.Replies == 0 || sum.Votes == 0 {
		t.Fatalf("summary = %+v, want something of everything", sum)
	}

	for name, coll := range map[string]int64{
		"users": int64(sum.Users), "news": int64(sum.Articles), "forum_threads": int64(sum.Threads),
		"forum_replies": int64(sum.Replies), "forum_votes": int64(sum.Votes),
	} {
		n, err := db.Collection(name).CountDocuments(ctx, map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		if n != coll {
			t.Errorf("%s has %d documents, want %d", name, n, coll)
		}
	}

	// Seeding a database that already has the accounts fails rather than
	// duplicating them.
	if _, err := seed.Run(ctx, db, time.Now().UTC()); err == nil {
		t.Error("second Run succeeded, want an error for the existing accounts")
	}
}
