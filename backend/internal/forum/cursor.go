package forum

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var ErrInvalidCursor = errors.New("invalid cursor")

// sortReplies is the cursor kind for a thread's replies, oldest first.
const sortReplies = "replies"

// Cursor is the position of the last item on a page: its sort key and ID,
// which breaks ties. Sort says which order it belongs to, so a cursor from
// one list can't be replayed against another.
type Cursor struct {
	Sort  string
	Time  time.Time // created_at or last_activity_at
	Score int       // for SortTop
	ID    bson.ObjectID
}

func threadCursor(sort string, t Thread) Cursor {
	c := Cursor{Sort: sort, ID: t.ID}
	switch sort {
	case SortTop:
		c.Score = t.Score
	case SortActive:
		c.Time = t.LastActivityAt
	default:
		c.Time = t.CreatedAt
	}

	return c
}

// EncodeCursor returns an opaque, URL-safe token for c.
func EncodeCursor(c Cursor) string {
	var key string
	if c.Sort == SortTop {
		key = strconv.Itoa(c.Score)
	} else {
		key = c.Time.UTC().Format(time.RFC3339Nano)
	}

	raw := c.Sort + "|" + key + "|" + c.ID.Hex()

	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursor parses a token produced by EncodeCursor for the given sort.
func DecodeCursor(token, sort string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}

	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != sort {
		return Cursor{}, ErrInvalidCursor
	}

	c := Cursor{Sort: sort}
	if c.ID, err = bson.ObjectIDFromHex(parts[2]); err != nil {
		return Cursor{}, ErrInvalidCursor
	}

	if sort == SortTop {
		c.Score, err = strconv.Atoi(parts[1])
	} else {
		c.Time, err = time.Parse(time.RFC3339Nano, parts[1])
	}
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}

	return c, nil
}
