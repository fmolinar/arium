package forum

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/user"
)

var (
	ErrForbidden     = errors.New("forbidden")
	ErrLocked        = errors.New("thread is locked")
	ErrEditExpired   = errors.New("edit window has passed")
	ErrOwnPost       = errors.New("can't vote for your own post")
	ErrNotDiscussion = errors.New("news discussions can't be edited")
	ErrUnverified    = errors.New("email address not confirmed")
)

// Profiles looks up accounts, for author names and for the admin role, which
// is read from the database so a demotion takes effect at once.
type Profiles interface {
	Profile(ctx context.Context, id string) (*user.User, error)
}

// Articles looks up news articles for discussion threads.
type Articles interface {
	Get(ctx context.Context, id string) (*news.Article, error)
}

type Service struct {
	repo     *Repository
	profiles Profiles
	articles Articles
	now      func() time.Time

	posts metric.Int64Counter
	votes metric.Int64Counter
}

func NewService(repo *Repository, profiles Profiles, articles Articles, meter metric.Meter) (*Service, error) {
	posts, err := meter.Int64Counter("forum.posts",
		metric.WithDescription("Forum posts created, by type (thread or reply)."),
		metric.WithUnit("{post}"))
	if err != nil {
		return nil, err
	}

	votes, err := meter.Int64Counter("forum.votes",
		metric.WithDescription("Forum votes cast or withdrawn, by action (add or remove)."),
		metric.WithUnit("{vote}"))
	if err != nil {
		return nil, err
	}

	return &Service{
		repo:     repo,
		profiles: profiles,
		articles: articles,
		// MongoDB stores milliseconds; truncating here makes what a write
		// returns match what a later read sees.
		now:   func() time.Time { return time.Now().UTC().Truncate(time.Millisecond) },
		posts: posts,
		votes: votes,
	}, nil
}

// Categories returns every category, in a fixed order, with its thread count.
func (s *Service) Categories(ctx context.Context) ([]Category, error) {
	stats, err := s.repo.CategoryStats(ctx)
	if err != nil {
		return nil, err
	}

	categories := make([]Category, 0, len(Categories))
	for _, slug := range Categories {
		c := stats[slug]
		c.Slug = slug
		categories = append(categories, c)
	}

	return categories, nil
}

// ListThreads returns one page of threads and the cursor for the next page.
// viewerID is "" for a signed-out visitor.
func (s *Service) ListThreads(ctx context.Context, viewerID string, q ThreadQuery) (*ThreadPage, error) {
	page := &ThreadPage{}

	if q.After == nil {
		pinned, err := s.repo.ListPinned(ctx, q.Category)
		if err != nil {
			return nil, err
		}
		page.Pinned = pinned
	}

	// Fetch one extra thread to know whether another page exists.
	limit := q.Limit
	q.Limit++

	items, err := s.repo.ListThreads(ctx, q)
	if err != nil {
		return nil, err
	}

	if len(items) > limit {
		items = items[:limit]
		page.NextCursor = EncodeCursor(threadCursor(q.Sort, items[limit-1]))
	}
	page.Items = items

	if err := s.markThreads(ctx, viewerID, page.Pinned, page.Items); err != nil {
		return nil, err
	}

	return page, nil
}

// Thread returns a thread; a deleted one comes back as a placeholder.
func (s *Service) Thread(ctx context.Context, viewerID, id string) (*Thread, error) {
	t, err := s.findThread(ctx, id)
	if err != nil {
		return nil, err
	}

	threads := []Thread{*t}
	if err := s.markThreads(ctx, viewerID, threads); err != nil {
		return nil, err
	}

	return &threads[0], nil
}

// Replies returns one page of a thread's replies, oldest first.
func (s *Service) Replies(ctx context.Context, viewerID string, q ReplyQuery) (*ReplyPage, error) {
	if _, err := s.repo.FindThread(ctx, q.ThreadID); err != nil {
		return nil, err
	}

	limit := q.Limit
	q.Limit++

	items, err := s.repo.ListReplies(ctx, q)
	if err != nil {
		return nil, err
	}

	page := &ReplyPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{Sort: sortReplies, Time: last.CreatedAt, ID: last.ID})
	}

	ids := make([]bson.ObjectID, len(page.Items))
	for i, r := range page.Items {
		ids[i] = r.ID
	}

	voted, err := s.repo.Voted(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}

	for i := range page.Items {
		page.Items[i].Voted = voted[page.Items[i].ID]
		page.Items[i].redact()
	}

	return page, nil
}

// ArticleDiscussion returns a news article and its thread, if anyone has
// replied yet. The article comes from the thread's snapshot when there is
// one, so a discussion outlives the article's expiry from the news feed.
func (s *Service) ArticleDiscussion(ctx context.Context, viewerID, articleID string) (*ArticleDiscussion, error) {
	t, err := s.repo.FindThreadByArticle(ctx, articleID)
	if err == nil {
		threads := []Thread{*t}
		if err := s.markThreads(ctx, viewerID, threads); err != nil {
			return nil, err
		}
		return &ArticleDiscussion{Article: *t.Article, Thread: &threads[0]}, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	ref, err := s.articleRef(ctx, articleID)
	if err != nil {
		return nil, err
	}

	return &ArticleDiscussion{Article: *ref}, nil
}

func (s *Service) CreateThread(ctx context.Context, viewerID string, req CreateThreadRequest) (*Thread, error) {
	author, err := s.author(ctx, viewerID)
	if err != nil {
		return nil, err
	}

	now := s.now()
	t := &Thread{
		Category:       req.Category,
		Title:          req.Title,
		Body:           req.Body,
		Author:         author,
		CreatedAt:      now,
		LastActivityAt: now,
	}

	if err := s.repo.CreateThread(ctx, t); err != nil {
		return nil, err
	}

	s.posts.Add(ctx, 1, metric.WithAttributes(attribute.String("type", "thread")))

	return t, nil
}

// UpdateThread lets the author change a thread's title and body within
// EditWindow of posting it.
func (s *Service) UpdateThread(ctx context.Context, viewerID, id string, req UpdateThreadRequest) (*Thread, error) {
	t, err := s.findThread(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Article != nil {
		return nil, ErrNotDiscussion
	}
	if err := s.checkEdit(t.Author, t.Deleted, t.CreatedAt, viewerID); err != nil {
		return nil, err
	}

	now := s.now()
	if err := s.repo.UpdateThread(ctx, t.ID, req.Title, req.Body, now); err != nil {
		return nil, err
	}

	t.Title, t.Body, t.EditedAt = req.Title, req.Body, &now

	return t, nil
}

// DeleteThread marks a thread deleted and erases its content. Its author or
// an admin may do it; the replies stay.
func (s *Service) DeleteThread(ctx context.Context, viewerID, id string) error {
	t, err := s.findThread(ctx, id)
	if err != nil {
		return err
	}
	if err := s.checkDelete(ctx, t.Author, viewerID); err != nil {
		return err
	}

	return s.repo.DeleteThread(ctx, t.ID, t.Article != nil)
}

// Moderate pins or locks a thread. Admins only.
func (s *Service) Moderate(ctx context.Context, viewerID, id string, req ModerateRequest) (*Thread, error) {
	if err := s.requireAdmin(ctx, viewerID); err != nil {
		return nil, err
	}

	t, err := s.findThread(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.repo.ModerateThread(ctx, t.ID, req); err != nil {
		return nil, err
	}

	if req.Pinned != nil {
		t.Pinned = *req.Pinned
	}
	if req.Locked != nil {
		t.Locked = *req.Locked
	}

	return t, nil
}

func (s *Service) Reply(ctx context.Context, viewerID, threadID string, req ReplyRequest) (*Reply, error) {
	t, err := s.findThread(ctx, threadID)
	if err != nil {
		return nil, err
	}

	return s.addReply(ctx, viewerID, t, req)
}

// ReplyToArticle replies to a news article's discussion, starting the thread
// if this is its first reply.
func (s *Service) ReplyToArticle(ctx context.Context, viewerID, articleID string, req ReplyRequest) (*ArticleReplyResponse, error) {
	// Check the account first, so a bad token can't create an empty thread.
	if _, err := s.author(ctx, viewerID); err != nil {
		return nil, err
	}

	t, err := s.repo.FindThreadByArticle(ctx, articleID)
	if errors.Is(err, ErrNotFound) {
		t, err = s.startDiscussion(ctx, articleID)
	}
	if err != nil {
		return nil, err
	}

	reply, err := s.addReply(ctx, viewerID, t, req)
	if err != nil {
		return nil, err
	}

	t.ReplyCount++
	t.LastActivityAt = reply.CreatedAt
	t.redact()

	return &ArticleReplyResponse{Thread: *t, Reply: *reply}, nil
}

func (s *Service) startDiscussion(ctx context.Context, articleID string) (*Thread, error) {
	ref, err := s.articleRef(ctx, articleID)
	if err != nil {
		return nil, err
	}

	// An article without a known topic is discussed under General.
	category := CategoryGeneral
	if len(ref.Tags) > 0 && slices.Contains(Categories, ref.Tags[0]) {
		category = ref.Tags[0]
	}

	now := s.now()

	return s.repo.EnsureArticleThread(ctx, Thread{
		Category:       category,
		Title:          ref.Title,
		Article:        ref,
		CreatedAt:      now,
		LastActivityAt: now,
	})
}

func (s *Service) addReply(ctx context.Context, viewerID string, t *Thread, req ReplyRequest) (*Reply, error) {
	if t.Deleted {
		return nil, ErrNotFound
	}
	if t.Locked {
		return nil, ErrLocked
	}

	author, err := s.author(ctx, viewerID)
	if err != nil {
		return nil, err
	}

	reply := &Reply{
		ThreadID:  t.ID,
		Body:      req.Body,
		Author:    author,
		CreatedAt: s.now(),
	}

	if err := s.repo.AddReply(ctx, reply); err != nil {
		return nil, err
	}

	s.posts.Add(ctx, 1, metric.WithAttributes(attribute.String("type", "reply")))

	return reply, nil
}

func (s *Service) UpdateReply(ctx context.Context, viewerID, id string, req ReplyRequest) (*Reply, error) {
	r, err := s.findReply(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkEdit(r.Author, r.Deleted, r.CreatedAt, viewerID); err != nil {
		return nil, err
	}

	now := s.now()
	if err := s.repo.UpdateReply(ctx, r.ID, req.Body, now); err != nil {
		return nil, err
	}

	r.Body, r.EditedAt = req.Body, &now

	return r, nil
}

func (s *Service) DeleteReply(ctx context.Context, viewerID, id string) error {
	r, err := s.findReply(ctx, id)
	if err != nil {
		return err
	}
	if err := s.checkDelete(ctx, r.Author, viewerID); err != nil {
		return err
	}

	return s.repo.DeleteReply(ctx, r.ID)
}

// VoteThread adds (up) or withdraws the viewer's vote on a thread.
func (s *Service) VoteThread(ctx context.Context, viewerID, id string, up bool) (*VoteResponse, error) {
	t, err := s.findThread(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Deleted {
		return nil, ErrNotFound
	}

	return s.vote(ctx, viewerID, targetThread, t.ID, t.Author, up)
}

// VoteReply adds (up) or withdraws the viewer's vote on a reply.
func (s *Service) VoteReply(ctx context.Context, viewerID, id string, up bool) (*VoteResponse, error) {
	r, err := s.findReply(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Deleted {
		return nil, ErrNotFound
	}

	return s.vote(ctx, viewerID, targetReply, r.ID, r.Author, up)
}

func (s *Service) vote(ctx context.Context, viewerID, targetType string, id bson.ObjectID, author *Author, up bool) (*VoteResponse, error) {
	if author != nil && author.ID == viewerID {
		return nil, ErrOwnPost
	}
	if _, err := s.author(ctx, viewerID); err != nil {
		return nil, err
	}

	var (
		changed bool
		err     error
	)
	if up {
		changed, err = s.repo.AddVote(ctx, Vote{TargetType: targetType, TargetID: id, UserID: viewerID, CreatedAt: s.now()})
	} else {
		changed, err = s.repo.RemoveVote(ctx, targetType, id, viewerID)
	}
	if err != nil {
		return nil, err
	}

	if changed {
		action := "remove"
		if up {
			action = "add"
		}
		s.votes.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action)))
	}

	score, err := s.score(ctx, targetType, id)
	if err != nil {
		return nil, err
	}

	return &VoteResponse{Score: score, Voted: up}, nil
}

func (s *Service) score(ctx context.Context, targetType string, id bson.ObjectID) (int, error) {
	if targetType == targetReply {
		r, err := s.repo.FindReply(ctx, id)
		if err != nil {
			return 0, err
		}
		return r.Score, nil
	}

	t, err := s.repo.FindThread(ctx, id)
	if err != nil {
		return 0, err
	}

	return t.Score, nil
}

// markThreads sets Voted from the viewer's votes and redacts deleted threads.
func (s *Service) markThreads(ctx context.Context, viewerID string, lists ...[]Thread) error {
	var ids []bson.ObjectID
	for _, list := range lists {
		for _, t := range list {
			ids = append(ids, t.ID)
		}
	}

	voted, err := s.repo.Voted(ctx, viewerID, ids)
	if err != nil {
		return err
	}

	for _, list := range lists {
		for i := range list {
			list[i].Voted = voted[list[i].ID]
			list[i].redact()
		}
	}

	return nil
}

// author returns the viewer as a post author, failing with ErrForbidden when
// the account no longer exists and ErrUnverified until its email address is
// confirmed. Posting and voting go through here, so an account made with
// someone else's address, or a throwaway one, can't take part.
func (s *Service) author(ctx context.Context, viewerID string) (*Author, error) {
	u, err := s.profiles.Profile(ctx, viewerID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, ErrForbidden
		}
		return nil, err
	}
	if !u.EmailVerified {
		return nil, ErrUnverified
	}

	return &Author{ID: u.ID.Hex(), Name: u.Name}, nil
}

func (s *Service) requireAdmin(ctx context.Context, viewerID string) error {
	u, err := s.profiles.Profile(ctx, viewerID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return ErrForbidden
		}
		return err
	}
	if u.Role != user.RoleAdmin {
		return ErrForbidden
	}

	return nil
}

func (s *Service) checkEdit(author *Author, deleted bool, createdAt time.Time, viewerID string) error {
	if deleted {
		return ErrNotFound
	}
	if author == nil || author.ID != viewerID {
		return ErrForbidden
	}
	if s.now().Sub(createdAt) > EditWindow {
		return ErrEditExpired
	}

	return nil
}

// checkDelete allows the author, or an admin, to delete a post.
func (s *Service) checkDelete(ctx context.Context, author *Author, viewerID string) error {
	if author != nil && author.ID == viewerID {
		return nil
	}

	return s.requireAdmin(ctx, viewerID)
}

func (s *Service) findThread(ctx context.Context, id string) (*Thread, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrNotFound
	}

	return s.repo.FindThread(ctx, oid)
}

func (s *Service) findReply(ctx context.Context, id string) (*Reply, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrNotFound
	}

	return s.repo.FindReply(ctx, oid)
}

func (s *Service) articleRef(ctx context.Context, articleID string) (*ArticleRef, error) {
	a, err := s.articles.Get(ctx, articleID)
	if err != nil {
		if errors.Is(err, news.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &ArticleRef{
		ID:          a.ID,
		Title:       a.Title,
		Summary:     a.Summary,
		URL:         a.URL,
		Source:      a.Source,
		Tags:        a.Tags,
		PublishedAt: a.PublishedAt,
	}, nil
}
