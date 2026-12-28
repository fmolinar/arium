// Package seed fills a database with mock data for PR previews and local
// development: accounts, news articles and forum posts. Everything is created
// through the feature services, so it always matches the current schema, and
// nothing in it is real: emails use the reserved .test domain and articles
// link to example.com.
package seed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.opentelemetry.io/otel/metric/noop"
	"golang.org/x/crypto/bcrypt"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/forum"
	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/user"
)

// Password is every mock account's password. The accounts exist only in
// preview and development databases.
const Password = "preview-password"

// Account is a mock account to sign in with.
type Account struct {
	Name     string
	Email    string
	Role     string
	Verified bool
}

// Accounts are the mock accounts Run creates, all with Password: an admin,
// verified users who wrote the forum posts, and an unverified user (who sees
// the resend banner and can't post).
var Accounts = []Account{
	{Name: "Ada Admin", Email: "admin@arium.test", Role: user.RoleAdmin, Verified: true},
	{Name: "Grace Hopper", Email: "grace@arium.test", Role: user.RoleUser, Verified: true},
	{Name: "Linus Ops", Email: "linus@arium.test", Role: user.RoleUser, Verified: true},
	{Name: "Margaret SRE", Email: "margaret@arium.test", Role: user.RoleUser, Verified: true},
	{Name: "Nora Newcomer", Email: "nora@arium.test", Role: user.RoleUser, Verified: false},
}

// Summary counts what Run created.
type Summary struct {
	Users    int
	Articles int
	Threads  int
	Replies  int
	Votes    int
}

func (s Summary) String() string {
	return fmt.Sprintf("%d users, %d articles, %d threads, %d replies, %d votes",
		s.Users, s.Articles, s.Threads, s.Replies, s.Votes)
}

// Run creates the indexes and the mock data in db, which should be empty:
// creating an account that exists fails. Article dates are relative to now,
// so the news always looks recent.
func Run(ctx context.Context, db *mongo.Database, now time.Time) (Summary, error) {
	var sum Summary

	userRepo := user.NewRepository(db)
	if err := userRepo.EnsureIndexes(ctx); err != nil {
		return sum, fmt.Errorf("user indexes: %w", err)
	}
	if err := user.NewTokenStore(db).EnsureIndexes(ctx); err != nil {
		return sum, fmt.Errorf("user token indexes: %w", err)
	}
	newsRepo := news.NewRepository(db)
	if err := newsRepo.EnsureIndexes(ctx); err != nil {
		return sum, fmt.Errorf("news indexes: %w", err)
	}
	forumRepo := forum.NewRepository(db)
	if err := forumRepo.EnsureIndexes(ctx); err != nil {
		return sum, fmt.Errorf("forum indexes: %w", err)
	}

	// No mailer or Turnstile: nothing here registers, verifies or emails.
	users := user.NewService(userRepo, nil, config.Config{}, nil, nil)
	newsSvc := news.NewService(newsRepo)
	forumSvc, err := forum.NewService(forumRepo, users, newsSvc, noop.NewMeterProvider().Meter("seed"))
	if err != nil {
		return sum, err
	}

	// Accounts, by email, as user IDs.
	hash, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.DefaultCost)
	if err != nil {
		return sum, err
	}
	ids := map[string]string{}
	for _, a := range Accounts {
		u := &user.User{Name: a.Name, Email: a.Email, PasswordHash: string(hash), Role: a.Role, EmailVerified: a.Verified}
		if err := userRepo.Create(ctx, u); err != nil {
			return sum, fmt.Errorf("create %s: %w", a.Email, err)
		}
		ids[a.Email] = u.ID.Hex()
		sum.Users++
	}
	admin, grace, linus, margaret := ids["admin@arium.test"], ids["grace@arium.test"], ids["linus@arium.test"], ids["margaret@arium.test"]

	// News.
	arts := articles(now)
	if _, err := newsSvc.Import(ctx, arts, now, 0); err != nil {
		return sum, fmt.Errorf("import articles: %w", err)
	}
	sum.Articles = len(arts)

	// Forum threads, one or more per category, with replies and votes.
	type post struct {
		author, category, title, body string
		replies                       []struct{ author, body string }
		voters                        []string
		pin                           bool
	}
	r := func(author, body string) struct{ author, body string } {
		return struct{ author, body string }{author, body}
	}
	posts := []post{
		{
			author: admin, category: forum.CategoryGeneral, pin: true,
			title: "Welcome to the Arium forum (preview data)",
			body: "This is **mock data** for a pull request preview. Nothing here is real, and every change you make " +
				"is thrown away on the next deploy.\n\nSign in as any `@arium.test` account with the password `" + Password + "`.",
			voters: []string{grace, linus, margaret},
		},
		{
			author: grace, category: "devops",
			title: "How do you keep Docker Compose stacks in sync across machines?",
			body:  "We run the same `compose.yaml` on three hosts and they drift. Do you template it, or pin everything in CI?",
			replies: []struct{ author, body string }{
				r(linus, "We deploy only from CI, never by hand. Anything changed on a host is overwritten by the next push."),
				r(margaret, "Same here, plus `docker compose config` in CI to catch interpolation mistakes before deploying."),
			},
			voters: []string{linus, margaret},
		},
		{
			author: margaret, category: "sre",
			title: "Multiwindow burn-rate alerts: what windows do you use?",
			body:  "The SRE workbook suggests 1h/5m at 14.4x and 6h/30m at 6x for paging. Has anyone tuned these for low traffic?",
			replies: []struct{ author, body string }{
				r(grace, "We add a minimum request count to the long window, otherwise a single 500 at night pages someone."),
			},
			voters: []string{grace},
		},
		{
			author: linus, category: "gitops",
			title: "Argo CD vs Flux in 2026",
			body:  "Starting a new cluster. Which one would you pick today, and why?",
			replies: []struct{ author, body string }{
				r(grace, "Argo CD for the UI if developers need to see what's deployed; Flux if it's only the platform team."),
				r(margaret, "Either works. Pick the one your team will actually read the docs for."),
			},
		},
		{
			author: grace, category: "devsecops",
			title:  "Signing container images in a small team",
			body:   "Is keyless signing with Sigstore worth it for a team of three, or is it overkill?",
			voters: []string{linus},
		},
		{
			author: margaret, category: "networking",
			title: "BGP sessions flapping after a firmware upgrade",
			body:  "Hold timers look fine. Anyone seen BFD misbehave after upgrading?",
		},
	}

	var threadIDs []string
	for _, p := range posts {
		t, err := forumSvc.CreateThread(ctx, p.author, forum.CreateThreadRequest{Category: p.category, Title: p.title, Body: p.body})
		if err != nil {
			return sum, fmt.Errorf("create thread %q: %w", p.title, err)
		}
		sum.Threads++
		threadIDs = append(threadIDs, t.ID.Hex())

		for _, rep := range p.replies {
			if _, err := forumSvc.Reply(ctx, rep.author, t.ID.Hex(), forum.ReplyRequest{Body: rep.body}); err != nil {
				return sum, fmt.Errorf("reply to %q: %w", p.title, err)
			}
			sum.Replies++
		}
		for _, v := range p.voters {
			if _, err := forumSvc.VoteThread(ctx, v, t.ID.Hex(), true); err != nil {
				return sum, fmt.Errorf("vote on %q: %w", p.title, err)
			}
			sum.Votes++
		}
		if p.pin {
			pinned := true
			if _, err := forumSvc.Moderate(ctx, admin, t.ID.Hex(), forum.ModerateRequest{Pinned: &pinned}); err != nil {
				return sum, fmt.Errorf("pin %q: %w", p.title, err)
			}
		}
	}

	// A news discussion, started by replying to the newest article.
	discussion := []struct{ author, body string }{
		r(linus, "Interesting read. Has anyone tried this in production yet?"),
		r(grace, "We did last month: worth it, but read the migration notes first."),
	}
	for _, d := range discussion {
		if _, err := forumSvc.ReplyToArticle(ctx, d.author, arts[0].ID, forum.ReplyRequest{Body: d.body}); err != nil {
			return sum, fmt.Errorf("discuss article: %w", err)
		}
		sum.Replies++
	}
	sum.Threads++

	return sum, nil
}

// articles returns mock news, newest first, spread over the last two weeks
// and across every topic.
func articles(now time.Time) []news.Article {
	items := []struct {
		title, summary, source string
		tags                   []string
	}{
		{"Kubernetes 1.36 graduates in-place pod resize", "Pods can change CPU and memory requests without a restart.", "Mock Kubernetes Blog", []string{"devops", "sre"}},
		{"A practical guide to error budgets for small teams", "How to set an SLO when you only get a few thousand requests a day.", "Mock SRE Weekly", []string{"sre"}},
		{"Flux 2.8 adds OCI artifact signing checks by default", "Unsigned artifacts are now rejected unless explicitly allowed.", "Mock GitOps News", []string{"gitops", "devsecops"}},
		{"Critical OpenSSH vulnerability patched in 10.3", "Upgrade now: a pre-auth bug affects default configurations.", "Mock Security Advisory", []string{"devsecops"}},
		{"Why we moved our CI runners back on-prem", "Cost, cache locality and GPU access drove the decision.", "Mock Engineering Blog", []string{"devops"}},
		{"BGP route leaks: lessons from last week's outage", "A misconfigured filter announced thousands of prefixes for 40 minutes.", "Mock Network Digest", []string{"networking", "sre"}},
		{"OpenTelemetry Collector reaches 1.0 for logs", "The logs signal is now stable across the core distribution.", "Mock Observability News", []string{"sre", "devops"}},
		{"Argo CD 3.4 brings progressive sync waves", "Applications can now gate each wave on health checks.", "Mock GitOps News", []string{"gitops"}},
		{"Supply-chain attacks on CI caches are rising", "Researchers show how poisoned caches survive across builds.", "Mock Security Advisory", []string{"devsecops", "devops"}},
		{"Network automation with intent-based configs", "Declaring the desired state of a fabric instead of device by device.", "Mock Network Digest", []string{"networking"}},
		{"Postmortem culture: writing the timeline first", "Teams that start with a timeline find causes faster.", "Mock SRE Weekly", []string{"sre"}},
		{"Terraform state in S3 now supports native locking", "No DynamoDB table needed for locking anymore.", "Mock Cloud Blog", []string{"devops", "gitops"}},
	}

	out := make([]news.Article, 0, len(items))
	for i, it := range items {
		url := fmt.Sprintf("https://example.com/arium-preview/%d", i+1)
		sum := sha256.Sum256([]byte(url))
		published := now.Add(-time.Duration(i) * 28 * time.Hour).UTC().Truncate(time.Second)
		out = append(out, news.Article{
			ID:          hex.EncodeToString(sum[:])[:16],
			Title:       it.title,
			Summary:     it.summary,
			Source:      it.source,
			URL:         url,
			Tags:        it.tags,
			PublishedAt: published,
			FetchedAt:   now.UTC().Truncate(time.Second),
			Origin:      "seed",
		})
	}

	return out
}
