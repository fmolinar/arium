package forum

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/fmolinar/arium/backend/internal/news"
)

const (
	maxBodyBytes = 32 << 10

	minTitleLen = 5
	maxTitleLen = 120
	maxPostLen  = 10000

	// EditWindow is how long authors can edit a post after creating it.
	EditWindow = 15 * time.Minute
)

// Sort orders for thread lists.
const (
	SortNew    = "new"    // created_at, newest first
	SortTop    = "top"    // score, highest first
	SortActive = "active" // last_activity_at, most recent first
)

var Sorts = []string{SortNew, SortTop, SortActive}

// CategoryGeneral is for threads that don't fit one topic: introductions,
// site feedback, broader questions. It's forum-only; news has no such tag.
const CategoryGeneral = "general"

// Categories are General followed by the news topics, so news and forum share
// one taxonomy.
var Categories = append([]string{CategoryGeneral}, news.Topics...)

// Author is a snapshot of the poster, taken when the post is created.
type Author struct {
	ID   string `bson:"id"   json:"id"`
	Name string `bson:"name" json:"name"`
}

// ArticleRef is a snapshot of the news article a discussion thread belongs
// to. News articles expire after the collector's retention period, but the
// discussion outlives them.
type ArticleRef struct {
	ID          string    `bson:"id"           json:"id"`
	Title       string    `bson:"title"        json:"title"`
	Summary     string    `bson:"summary"      json:"summary"`
	URL         string    `bson:"url"          json:"url"`
	Source      string    `bson:"source"       json:"source"`
	Tags        []string  `bson:"tags"         json:"tags"`
	PublishedAt time.Time `bson:"published_at" json:"publishedAt"`
}

// Thread is a forum thread. A news discussion has Article set and no Author or
// Body: the article itself is the opening post, and the thread is created
// with its first reply.
type Thread struct {
	ID             bson.ObjectID `bson:"_id,omitempty"     json:"id"`
	Category       string        `bson:"category"          json:"category"`
	Title          string        `bson:"title"             json:"title"`
	Body           string        `bson:"body"              json:"body"`
	Author         *Author       `bson:"author,omitempty"  json:"author,omitempty"`
	Article        *ArticleRef   `bson:"article,omitempty" json:"article,omitempty"`
	Score          int           `bson:"score"             json:"score"`
	ReplyCount     int           `bson:"reply_count"       json:"replyCount"`
	Pinned         bool          `bson:"pinned"            json:"pinned"`
	Locked         bool          `bson:"locked"            json:"locked"`
	Deleted        bool          `bson:"deleted"           json:"deleted"`
	CreatedAt      time.Time     `bson:"created_at"        json:"createdAt"`
	EditedAt       *time.Time    `bson:"edited_at"         json:"editedAt,omitempty"`
	LastActivityAt time.Time     `bson:"last_activity_at"  json:"lastActivityAt"`

	// Voted says whether the signed-in viewer upvoted it. Not stored.
	Voted bool `bson:"-" json:"voted"`
}

// Reply is a post in a thread. Replies are flat: they answer the thread, not
// each other.
type Reply struct {
	ID        bson.ObjectID `bson:"_id,omitempty"    json:"id"`
	ThreadID  bson.ObjectID `bson:"thread_id"        json:"threadId"`
	Body      string        `bson:"body"             json:"body"`
	Author    *Author       `bson:"author,omitempty" json:"author,omitempty"`
	Score     int           `bson:"score"            json:"score"`
	Deleted   bool          `bson:"deleted"          json:"deleted"`
	CreatedAt time.Time     `bson:"created_at"       json:"createdAt"`
	EditedAt  *time.Time    `bson:"edited_at"        json:"editedAt,omitempty"`

	Voted bool `bson:"-" json:"voted"`
}

// Vote is one user's upvote of a thread or reply. The unique index on
// (target_id, user_id) is what makes votes one per user.
type Vote struct {
	ID         bson.ObjectID `bson:"_id,omitempty"`
	TargetType string        `bson:"target_type"`
	TargetID   bson.ObjectID `bson:"target_id"`
	UserID     string        `bson:"user_id"`
	CreatedAt  time.Time     `bson:"created_at"`
}

const (
	targetThread = "thread"
	targetReply  = "reply"
)

type Category struct {
	Slug           string     `json:"slug"`
	ThreadCount    int        `json:"threadCount"`
	LastActivityAt *time.Time `json:"lastActivityAt,omitempty"`
}

type ThreadQuery struct {
	Category string // empty means every category
	Sort     string
	After    *Cursor
	Limit    int
}

type ThreadPage struct {
	// Pinned threads come first, on the first page only.
	Pinned     []Thread `json:"pinned,omitempty"`
	Items      []Thread `json:"items"`
	NextCursor string   `json:"nextCursor,omitempty"`
}

type ReplyQuery struct {
	ThreadID bson.ObjectID
	After    *Cursor
	Limit    int
}

type ReplyPage struct {
	Items      []Reply `json:"items"`
	NextCursor string  `json:"nextCursor,omitempty"`
}

// ArticleDiscussion is a news article and its thread, which is nil until
// someone replies.
type ArticleDiscussion struct {
	Article ArticleRef `json:"article"`
	Thread  *Thread    `json:"thread"`
}

type CreateThreadRequest struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

type UpdateThreadRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type ReplyRequest struct {
	Body string `json:"body"`
}

// ModerateRequest changes a thread's flags; nil fields are left alone.
type ModerateRequest struct {
	Pinned *bool `json:"pinned"`
	Locked *bool `json:"locked"`
}

// VoteResponse is a post's score after a vote and whether the viewer's vote
// stands.
type VoteResponse struct {
	Score int  `json:"score"`
	Voted bool `json:"voted"`
}

type ArticleReplyResponse struct {
	Thread Thread `json:"thread"`
	Reply  Reply  `json:"reply"`
}

func (r *CreateThreadRequest) normalize() {
	r.Category = strings.TrimSpace(r.Category)
	r.Title = strings.TrimSpace(r.Title)
	r.Body = strings.TrimSpace(r.Body)
}

// validate returns a message for the client, or "" when the request is valid.
func (r *CreateThreadRequest) validate() string {
	if !slices.Contains(Categories, r.Category) {
		return "category must be one of " + strings.Join(Categories, ", ")
	}
	if msg := validateTitle(r.Title); msg != "" {
		return msg
	}

	return validatePost(r.Body)
}

func (r *UpdateThreadRequest) normalize() {
	r.Title = strings.TrimSpace(r.Title)
	r.Body = strings.TrimSpace(r.Body)
}

func (r *UpdateThreadRequest) validate() string {
	if msg := validateTitle(r.Title); msg != "" {
		return msg
	}

	return validatePost(r.Body)
}

func (r *ReplyRequest) normalize() {
	r.Body = strings.TrimSpace(r.Body)
}

func (r *ReplyRequest) validate() string {
	return validatePost(r.Body)
}

func validateTitle(title string) string {
	if n := utf8.RuneCountInString(title); n < minTitleLen || n > maxTitleLen {
		return "title must be 5 to 120 characters"
	}

	return ""
}

func validatePost(body string) string {
	if body == "" {
		return "body is required"
	}
	if utf8.RuneCountInString(body) > maxPostLen {
		return "body must be at most 10000 characters"
	}

	return ""
}

// redact hides what a deleted post said and who wrote it, keeping the
// placeholder so the replies around it still make sense. Deleting already
// erases both from the database; this covers a post read before that.
func (t *Thread) redact() {
	if t.Deleted {
		t.Body = ""
		t.Author = nil
		if t.Article == nil {
			t.Title = "[deleted]"
		}
	}
}

func (r *Reply) redact() {
	if r.Deleted {
		r.Body = ""
		r.Author = nil
	}
}
