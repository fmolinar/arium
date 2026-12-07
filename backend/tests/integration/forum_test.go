//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/fmolinar/arium/backend/internal/forum"
	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/user"
)

type threadPage struct {
	Pinned     []forum.Thread `json:"pinned"`
	Items      []forum.Thread `json:"items"`
	NextCursor string         `json:"nextCursor"`
}

type replyPage struct {
	Items      []forum.Reply `json:"items"`
	NextCursor string        `json:"nextCursor"`
}

// forumUser registers an account through the service, which skips the
// per-address limit on /users/register, and returns its token and ID.
func forumUser(t *testing.T, name string) (token, id string) {
	t.Helper()

	addr := uniqueEmail(t)
	resp, err := userService.Register(context.Background(), user.RegisterRequest{
		Name: name, Email: addr, Password: "correct horse",
	}, "")
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}

	// Posting needs a confirmed email: follow the link sign-up sent.
	if _, err := userService.VerifyEmail(context.Background(), mailbox.waitForLink(t, addr, "Confirm", 1)); err != nil {
		t.Fatalf("verify %s: %v", name, err)
	}

	return resp.Token, resp.User.ID.Hex()
}

func TestForumNeedsConfirmedEmail(t *testing.T) {
	alice, _ := forumUser(t, "Alice")

	resp := request(t, http.MethodPost, "/api/v1/forum/threads", alice, map[string]string{
		"category": "sre", "title": "Confirmed users only", "body": "hi",
	})
	expectStatus(t, resp, http.StatusCreated, "confirmed user posts")
	thread := decodeJSON[forum.Thread](t, resp)

	unconfirmed, err := userService.Register(context.Background(), user.RegisterRequest{
		Name: "Newbie", Email: uniqueEmail(t), Password: "correct horse",
	}, "")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/forum/threads"},
		{http.MethodPost, "/api/v1/forum/threads/" + thread.ID.Hex() + "/replies"},
		{http.MethodPut, "/api/v1/forum/threads/" + thread.ID.Hex() + "/vote"},
	} {
		resp := request(t, tc.method, tc.path, unconfirmed.Token, map[string]string{
			"category": "sre", "title": "Not yet confirmed", "body": "hi",
		})
		resp.Body.Close()
		expectStatus(t, resp, http.StatusForbidden, "unconfirmed "+tc.method+" "+tc.path)
	}
}

func expectStatus(t *testing.T, resp *http.Response, want int, what string) {
	t.Helper()

	if resp.StatusCode != want {
		body := decodeJSON[map[string]any](t, resp)
		t.Fatalf("%s: status %d, want %d (%v)", what, resp.StatusCode, want, body)
	}
}

func TestForumThreadFlow(t *testing.T) {
	alice, aliceID := forumUser(t, "Alice")
	bob, _ := forumUser(t, "Bob")

	// Posting needs a token; reading doesn't.
	resp := request(t, http.MethodPost, "/api/v1/forum/threads", "", map[string]string{
		"category": "sre", "title": "Anonymous thread", "body": "hi",
	})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusUnauthorized, "anonymous post")

	resp = request(t, http.MethodPost, "/api/v1/forum/threads", alice, map[string]string{
		"category": "frontend", "title": "Wrong category", "body": "hi",
	})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusBadRequest, "bad category")

	resp = request(t, http.MethodPost, "/api/v1/forum/threads", alice, map[string]string{
		"category": "sre", "title": "  How do you set error budgets?  ", "body": "Asking for a friend.",
	})
	expectStatus(t, resp, http.StatusCreated, "create thread")
	thread := decodeJSON[forum.Thread](t, resp)
	if thread.Title != "How do you set error budgets?" || thread.Author == nil || thread.Author.ID != aliceID || thread.Author.Name != "Alice" {
		t.Fatalf("created thread = %+v", thread)
	}
	threadPath := "/api/v1/forum/threads/" + thread.ID.Hex()

	// Bob replies; the thread's count and activity follow.
	resp = request(t, http.MethodPost, threadPath+"/replies", bob, map[string]string{"body": "Start from your SLO."})
	expectStatus(t, resp, http.StatusCreated, "reply")
	reply := decodeJSON[forum.Reply](t, resp)

	resp = request(t, http.MethodGet, threadPath, "", nil)
	expectStatus(t, resp, http.StatusOK, "get thread")
	if got := decodeJSON[forum.Thread](t, resp); got.ReplyCount != 1 || !got.LastActivityAt.Equal(reply.CreatedAt) {
		t.Fatalf("after reply: count %d, activity %v, want 1 and %v", got.ReplyCount, got.LastActivityAt, reply.CreatedAt)
	}

	// Votes: once per user, never your own, and the viewer sees their own.
	resp = request(t, http.MethodPut, threadPath+"/vote", alice, nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusBadRequest, "self vote")

	for range 2 {
		resp = request(t, http.MethodPut, threadPath+"/vote", bob, nil)
		expectStatus(t, resp, http.StatusOK, "vote")
		if v := decodeJSON[forum.VoteResponse](t, resp); v.Score != 1 || !v.Voted {
			t.Fatalf("vote = %+v, want score 1, voted", v)
		}
	}

	resp = request(t, http.MethodGet, "/api/v1/forum/threads?category=sre&sort=top", bob, nil)
	expectStatus(t, resp, http.StatusOK, "list as bob")
	page := decodeJSON[threadPage](t, resp)
	if len(page.Items) == 0 || page.Items[0].ID != thread.ID || !page.Items[0].Voted || page.Items[0].Score != 1 {
		t.Fatalf("bob's top list = %+v", page.Items)
	}

	resp = request(t, http.MethodGet, "/api/v1/forum/threads?category=sre&sort=top", "", nil)
	expectStatus(t, resp, http.StatusOK, "list anonymously")
	if page := decodeJSON[threadPage](t, resp); page.Items[0].Voted {
		t.Fatal("anonymous list says voted")
	}

	resp = request(t, http.MethodDelete, threadPath+"/vote", bob, nil)
	expectStatus(t, resp, http.StatusOK, "unvote")
	if v := decodeJSON[forum.VoteResponse](t, resp); v.Score != 0 || v.Voted {
		t.Fatalf("unvote = %+v, want score 0", v)
	}

	// Only the author edits, and only their own post.
	resp = request(t, http.MethodPatch, threadPath, bob, map[string]string{"title": "Bob was here", "body": "x"})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusForbidden, "edit someone else's thread")

	resp = request(t, http.MethodPatch, threadPath, alice, map[string]string{"title": "How do you set SLOs?", "body": "Edited."})
	expectStatus(t, resp, http.StatusOK, "edit own thread")
	if edited := decodeJSON[forum.Thread](t, resp); edited.Title != "How do you set SLOs?" || edited.EditedAt == nil {
		t.Fatalf("edited thread = %+v", edited)
	}

	// Deleting a reply leaves a placeholder without author or text.
	resp = request(t, http.MethodDelete, "/api/v1/forum/replies/"+reply.ID.Hex(), alice, nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusForbidden, "delete someone else's reply")

	resp = request(t, http.MethodDelete, "/api/v1/forum/replies/"+reply.ID.Hex(), bob, nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusNoContent, "delete own reply")

	resp = request(t, http.MethodGet, threadPath+"/replies", "", nil)
	expectStatus(t, resp, http.StatusOK, "list replies")
	replies := decodeJSON[replyPage](t, resp)
	if len(replies.Items) != 1 || !replies.Items[0].Deleted || replies.Items[0].Body != "" || replies.Items[0].Author != nil {
		t.Fatalf("replies after delete = %+v", replies.Items)
	}

	// A deleted thread drops out of lists.
	resp = request(t, http.MethodDelete, threadPath, alice, nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusNoContent, "delete own thread")

	resp = request(t, http.MethodGet, "/api/v1/forum/threads?category=sre", "", nil)
	expectStatus(t, resp, http.StatusOK, "list after delete")
	for _, th := range decodeJSON[threadPage](t, resp).Items {
		if th.ID == thread.ID {
			t.Fatal("deleted thread still listed")
		}
	}

	resp = request(t, http.MethodPost, threadPath+"/replies", bob, map[string]string{"body": "Too late."})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusNotFound, "reply to deleted thread")
}

func TestForumModeration(t *testing.T) {
	alice, _ := forumUser(t, "Alice")

	adminEmail := uniqueEmail(t)
	if _, err := userService.EnsureAdmin(context.Background(), user.RegisterRequest{
		Name: "Mod", Email: adminEmail, Password: "correct horse",
	}); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	login, err := userService.Login(context.Background(), user.LoginRequest{Email: adminEmail, Password: "correct horse"})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	admin := login.Token

	resp := request(t, http.MethodPost, "/api/v1/forum/threads", alice, map[string]string{
		"category": "gitops", "title": "Argo or Flux?", "body": "Go.",
	})
	expectStatus(t, resp, http.StatusCreated, "create thread")
	thread := decodeJSON[forum.Thread](t, resp)
	threadPath := "/api/v1/forum/threads/" + thread.ID.Hex()

	resp = request(t, http.MethodPatch, threadPath+"/moderation", alice, map[string]bool{"locked": true})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusForbidden, "user moderates")

	resp = request(t, http.MethodPatch, threadPath+"/moderation", admin, map[string]bool{"locked": true, "pinned": true})
	expectStatus(t, resp, http.StatusOK, "admin moderates")
	if got := decodeJSON[forum.Thread](t, resp); !got.Locked || !got.Pinned {
		t.Fatalf("moderated thread = %+v", got)
	}

	resp = request(t, http.MethodPost, threadPath+"/replies", alice, map[string]string{"body": "Flux."})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusConflict, "reply to locked thread")

	// Pinned threads lead the first page only, and aren't repeated in items.
	resp = request(t, http.MethodGet, "/api/v1/forum/threads?category=gitops", "", nil)
	expectStatus(t, resp, http.StatusOK, "list")
	page := decodeJSON[threadPage](t, resp)
	if len(page.Pinned) != 1 || page.Pinned[0].ID != thread.ID {
		t.Fatalf("pinned = %+v", page.Pinned)
	}
	for _, th := range page.Items {
		if th.ID == thread.ID {
			t.Fatal("pinned thread repeated in items")
		}
	}

	// Admins can delete anyone's thread.
	resp = request(t, http.MethodDelete, threadPath, admin, nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusNoContent, "admin deletes")
}

func TestForumArticleDiscussion(t *testing.T) {
	ctx := context.Background()
	alice, _ := forumUser(t, "Alice")
	bob, _ := forumUser(t, "Bob")

	now := time.Now().UTC().Truncate(time.Millisecond)
	article := news.Article{
		ID: fmt.Sprintf("forum-article-%d", now.UnixNano()), Title: "BGP leak takes down a CDN",
		Summary: "What happened.", Source: "Example", URL: "https://example.com/bgp",
		// Fetched two hours ago, so expiring articles older than an hour
		// removes it without touching other tests' articles.
		Tags: []string{"networking", "sre"}, PublishedAt: now, FetchedAt: now.Add(-2 * time.Hour),
	}
	if _, err := newsService.Import(ctx, []news.Article{article}, now, 0); err != nil {
		t.Fatalf("import article: %v", err)
	}
	path := "/api/v1/forum/articles/" + article.ID

	resp := request(t, http.MethodGet, "/api/v1/forum/articles/no-such-article", "", nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusNotFound, "unknown article")

	// No thread until the first reply.
	resp = request(t, http.MethodGet, path, "", nil)
	expectStatus(t, resp, http.StatusOK, "discussion before replies")
	before := decodeJSON[forum.ArticleDiscussion](t, resp)
	if before.Thread != nil || before.Article.Title != article.Title {
		t.Fatalf("before replies = %+v", before)
	}

	// Two first replies at once still make one thread.
	results := make(chan forum.ArticleReplyResponse, 2)
	for _, token := range []string{alice, bob} {
		go func() {
			resp := request(t, http.MethodPost, path+"/replies", token, map[string]string{"body": "First!"})
			if resp.StatusCode != http.StatusCreated {
				resp.Body.Close()
				t.Errorf("article reply: status %d", resp.StatusCode)
				results <- forum.ArticleReplyResponse{}
				return
			}
			results <- decodeJSON[forum.ArticleReplyResponse](t, resp)
		}()
	}
	first, second := <-results, <-results
	if t.Failed() {
		t.FailNow()
	}
	if first.Thread.ID != second.Thread.ID {
		t.Fatalf("concurrent first replies made two threads: %s and %s", first.Thread.ID.Hex(), second.Thread.ID.Hex())
	}

	thread := first.Thread
	if thread.Category != "networking" || thread.Author != nil || thread.Article == nil || thread.Title != article.Title {
		t.Fatalf("discussion thread = %+v", thread)
	}

	// Nobody owns a discussion, so nobody edits it.
	resp = request(t, http.MethodPatch, "/api/v1/forum/threads/"+thread.ID.Hex(), alice, map[string]string{"title": "Hijacked title", "body": "x"})
	resp.Body.Close()
	expectStatus(t, resp, http.StatusConflict, "edit discussion")

	// The discussion outlives the article's expiry from the news feed.
	if _, err := newsService.Import(ctx, nil, now, time.Hour); err != nil {
		t.Fatalf("expire articles: %v", err)
	}

	resp = request(t, http.MethodGet, path, "", nil)
	expectStatus(t, resp, http.StatusOK, "discussion after expiry")
	after := decodeJSON[forum.ArticleDiscussion](t, resp)
	if after.Thread == nil || after.Thread.ReplyCount != 2 || after.Article.URL != article.URL {
		t.Fatalf("after expiry = %+v", after)
	}

	resp = request(t, http.MethodGet, "/api/v1/forum/threads?category=networking&sort=new", "", nil)
	expectStatus(t, resp, http.StatusOK, "list discussions")
	if page := decodeJSON[threadPage](t, resp); len(page.Items) == 0 || page.Items[0].ID != thread.ID {
		t.Fatalf("networking list = %+v", page.Items)
	}
}

func TestForumPaging(t *testing.T) {
	alice, _ := forumUser(t, "Alice")

	// Posting is limited to a burst of 5 per user, so make the threads as
	// several users.
	var created []string
	for i := range 6 {
		token := alice
		if i >= 3 {
			token, _ = forumUser(t, fmt.Sprintf("Poster %d", i))
		}
		resp := request(t, http.MethodPost, "/api/v1/forum/threads", token, map[string]string{
			"category": "devsecops", "title": fmt.Sprintf("Paging thread %d", i), "body": "body",
		})
		expectStatus(t, resp, http.StatusCreated, "create thread")
		created = append(created, decodeJSON[forum.Thread](t, resp).ID.Hex())
	}

	var seen []string
	cursor := ""
	for range 10 {
		path := "/api/v1/forum/threads?category=devsecops&sort=new&limit=4"
		if cursor != "" {
			path += "&cursor=" + cursor
		}

		resp := request(t, http.MethodGet, path, "", nil)
		expectStatus(t, resp, http.StatusOK, "page")
		page := decodeJSON[threadPage](t, resp)
		for _, th := range page.Items {
			seen = append(seen, th.ID.Hex())
		}

		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}

	if len(seen) != len(created) {
		t.Fatalf("paged through %d threads, want %d", len(seen), len(created))
	}
	for i := range created {
		if seen[i] != created[len(created)-1-i] {
			t.Fatalf("page order = %v, want newest first of %v", seen, created)
		}
	}

	resp := request(t, http.MethodGet, "/api/v1/forum/threads?sort=top&cursor="+cursor+"x", "", nil)
	resp.Body.Close()
	expectStatus(t, resp, http.StatusBadRequest, "bad cursor")
}
