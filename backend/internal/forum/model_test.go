package forum

import (
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCreateThreadRequestValidate(t *testing.T) {
	general := CreateThreadRequest{Category: CategoryGeneral, Title: "Welcome to the forum", Body: "Say hi."}
	if msg := general.validate(); msg != "" {
		t.Fatalf("general category: %q", msg)
	}

	valid := CreateThreadRequest{Category: "sre", Title: "  Error budgets in practice ", Body: " How do you spend yours? "}
	valid.normalize()
	if msg := valid.validate(); msg != "" {
		t.Fatalf("valid request: %q", msg)
	}
	if valid.Title != "Error budgets in practice" || valid.Body != "How do you spend yours?" {
		t.Fatalf("normalize didn't trim: %+v", valid)
	}

	for name, req := range map[string]CreateThreadRequest{
		"unknown category": {Category: "frontend", Title: "A fine title", Body: "body"},
		"short title":      {Category: "sre", Title: "Hi", Body: "body"},
		"long title":       {Category: "sre", Title: strings.Repeat("a", maxTitleLen+1), Body: "body"},
		"empty body":       {Category: "sre", Title: "A fine title", Body: "   "},
		"long body":        {Category: "sre", Title: "A fine title", Body: strings.Repeat("a", maxPostLen+1)},
	} {
		req.normalize()
		if req.validate() == "" {
			t.Errorf("%s: accepted", name)
		}
	}

	// Limits count characters, not bytes.
	accented := CreateThreadRequest{Category: "sre", Title: strings.Repeat("é", maxTitleLen), Body: strings.Repeat("é", maxPostLen)}
	if msg := accented.validate(); msg != "" {
		t.Errorf("multi-byte at the limit: %q", msg)
	}
}

func TestCursorRoundTrip(t *testing.T) {
	id := bson.NewObjectID()
	at := time.Date(2026, 12, 6, 10, 30, 0, 123456789, time.UTC)

	for _, c := range []Cursor{
		{Sort: SortNew, Time: at, ID: id},
		{Sort: SortActive, Time: at, ID: id},
		{Sort: SortTop, Score: -3, ID: id},
		{Sort: sortReplies, Time: at, ID: id},
	} {
		got, err := DecodeCursor(EncodeCursor(c), c.Sort)
		if err != nil {
			t.Fatalf("%s: %v", c.Sort, err)
		}
		if got != c {
			t.Errorf("%s: round trip = %+v, want %+v", c.Sort, got, c)
		}
	}

	// A cursor only fits the order it came from.
	token := EncodeCursor(Cursor{Sort: SortNew, Time: at, ID: id})
	if _, err := DecodeCursor(token, SortTop); err == nil {
		t.Error("new cursor accepted for top")
	}

	for _, bad := range []string{"", "!!!", "bmV3fHh8eQ"} {
		if _, err := DecodeCursor(bad, SortNew); err == nil {
			t.Errorf("DecodeCursor(%q) accepted", bad)
		}
	}
}

func TestRedact(t *testing.T) {
	th := Thread{Title: "Mine", Body: "secret", Author: &Author{ID: "u1", Name: "Ann"}, Deleted: true}
	th.redact()
	if th.Body != "" || th.Author != nil || th.Title != "[deleted]" {
		t.Errorf("deleted thread = %+v", th)
	}

	discussion := Thread{Title: "Article title", Article: &ArticleRef{ID: "a1"}, Deleted: true}
	discussion.redact()
	if discussion.Title != "Article title" {
		t.Errorf("deleted discussion lost its article title: %q", discussion.Title)
	}

	r := Reply{Body: "hello", Author: &Author{ID: "u1"}}
	r.redact()
	if r.Body != "hello" || r.Author == nil {
		t.Errorf("live reply redacted: %+v", r)
	}
}
