// Command admin creates an admin account, or promotes an existing account to
// admin. Registration over the API only ever creates plain users, so this is
// the only way to get one, and it needs direct access to the database:
//
//	go run ./cmd/admin -email you@example.com -name "Your Name"
//	docker compose exec -it backend ./admin -email you@example.com -name "Your Name"
//
// It prompts for the password when creating an account (or reads one line
// from stdin when that isn't a terminal). MONGO_URI and MONGO_DB select the
// database, as for the API.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace/noop"
	"golang.org/x/term"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/database"
	"github.com/fmolinar/arium/backend/internal/user"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "admin:", err)
		os.Exit(1)
	}
}

func run() error {
	email := flag.String("email", "", "email of the account to create or promote (required)")
	name := flag.String("name", "", "name for a new account (default: the part of the email before @)")
	mongoURI := flag.String("mongo-uri", getEnv("MONGO_URI", "mongodb://localhost:27017/arium"), "MongoDB connection string (env MONGO_URI)")
	mongoDB := flag.String("mongo-db", getEnv("MONGO_DB", "arium"), "MongoDB database (env MONGO_DB)")
	flag.Parse()

	if strings.TrimSpace(*email) == "" {
		flag.Usage()
		return errors.New("-email is required")
	}
	if *name == "" {
		*name, _, _ = strings.Cut(strings.TrimSpace(*email), "@")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	client, err := database.Connect(ctx, *mongoURI, noop.NewTracerProvider())
	if err != nil {
		return fmt.Errorf("connect to MongoDB: %w", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	repo := user.NewRepository(client.Database(*mongoDB))
	if err := repo.EnsureIndexes(ctx); err != nil {
		return fmt.Errorf("ensure user indexes: %w", err)
	}

	// EnsureAdmin needs only the repository: it issues no tokens or links
	// and sends no email.
	svc := user.NewService(repo, nil, config.Config{}, nil, nil)

	req := user.RegisterRequest{Name: *name, Email: *email}

	exists := true
	if _, err := repo.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(*email))); errors.Is(err, user.ErrNotFound) {
		exists = false
	} else if err != nil {
		return err
	}

	if !exists {
		if req.Password, err = readPassword(); err != nil {
			return err
		}
	}

	created, err := svc.EnsureAdmin(ctx, req)
	if err != nil {
		return err
	}

	if created {
		fmt.Printf("created admin %s\n", req.Email)
	} else {
		fmt.Printf("promoted %s to admin\n", req.Email)
	}

	return nil
}

func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}

		return strings.TrimRight(line, "\r\n"), nil
	}

	fmt.Fprint(os.Stderr, "Password for the new admin (8-72 characters): ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}

	fmt.Fprint(os.Stderr, "Repeat it: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}

	if string(first) != string(second) {
		return "", errors.New("passwords don't match")
	}

	return string(first), nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
