package forum

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	threads *mongo.Collection
	replies *mongo.Collection
	votes   *mongo.Collection
}

func NewRepository(db *mongo.Database) *Repository {
	return &Repository{
		threads: db.Collection("forum_threads"),
		replies: db.Collection("forum_replies"),
		votes:   db.Collection("forum_votes"),
	}
}

func (r *Repository) EnsureIndexes(ctx context.Context) error {
	var threadIndexes []mongo.IndexModel
	// One per sort, with and without the category filter.
	for _, key := range []string{"created_at", "last_activity_at", "score"} {
		threadIndexes = append(threadIndexes,
			mongo.IndexModel{Keys: bson.D{{Key: key, Value: -1}, {Key: "_id", Value: -1}}},
			mongo.IndexModel{Keys: bson.D{{Key: "category", Value: 1}, {Key: key, Value: -1}, {Key: "_id", Value: -1}}},
		)
	}
	// One discussion per news article.
	threadIndexes = append(threadIndexes, mongo.IndexModel{
		Keys: bson.D{{Key: "article.id", Value: 1}},
		Options: options.Index().SetUnique(true).
			SetPartialFilterExpression(bson.M{"article.id": bson.M{"$exists": true}}),
	})

	if _, err := r.threads.Indexes().CreateMany(ctx, threadIndexes); err != nil {
		return err
	}

	if _, err := r.replies.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "thread_id", Value: 1}, {Key: "created_at", Value: 1}, {Key: "_id", Value: 1}},
	}); err != nil {
		return err
	}

	_, err := r.votes.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "target_id", Value: 1}, {Key: "user_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	})

	return err
}

func (r *Repository) CreateThread(ctx context.Context, t *Thread) error {
	res, err := r.threads.InsertOne(ctx, t)
	if err != nil {
		return err
	}

	t.ID = res.InsertedID.(bson.ObjectID)

	return nil
}

func (r *Repository) FindThread(ctx context.Context, id bson.ObjectID) (*Thread, error) {
	return findOne[Thread](ctx, r.threads, bson.M{"_id": id})
}

func (r *Repository) FindThreadByArticle(ctx context.Context, articleID string) (*Thread, error) {
	return findOne[Thread](ctx, r.threads, bson.M{"article.id": articleID})
}

// EnsureArticleThread returns the discussion thread for t.Article, creating
// it from t if there is none.
func (r *Repository) EnsureArticleThread(ctx context.Context, t Thread) (*Thread, error) {
	stored, err := r.FindThreadByArticle(ctx, t.Article.ID)
	if !errors.Is(err, ErrNotFound) {
		return stored, err
	}

	if err := r.CreateThread(ctx, &t); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			// Another request created it since the lookup.
			return r.FindThreadByArticle(ctx, t.Article.ID)
		}
		return nil, err
	}

	return &t, nil
}

// ListThreads returns up to q.Limit threads that aren't pinned or deleted, in
// q.Sort order.
func (r *Repository) ListThreads(ctx context.Context, q ThreadQuery) ([]Thread, error) {
	filter := bson.D{{Key: "deleted", Value: false}, {Key: "pinned", Value: false}}
	if q.Category != "" {
		filter = append(filter, bson.E{Key: "category", Value: q.Category})
	}

	key := sortKey(q.Sort)
	if q.After != nil {
		var value any = q.After.Time
		if q.Sort == SortTop {
			value = q.After.Score
		}

		filter = append(filter, bson.E{Key: "$or", Value: bson.A{
			bson.M{key: bson.M{"$lt": value}},
			bson.M{key: value, "_id": bson.M{"$lt": q.After.ID}},
		}})
	}

	opts := options.Find().
		SetSort(bson.D{{Key: key, Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(q.Limit))

	return findMany[Thread](ctx, r.threads, filter, opts)
}

// ListPinned returns the pinned threads in category (every category when
// empty), most recently active first.
func (r *Repository) ListPinned(ctx context.Context, category string) ([]Thread, error) {
	filter := bson.M{"deleted": false, "pinned": true}
	if category != "" {
		filter["category"] = category
	}

	opts := options.Find().SetSort(bson.D{{Key: "last_activity_at", Value: -1}}).SetLimit(20)

	return findMany[Thread](ctx, r.threads, filter, opts)
}

func sortKey(sort string) string {
	switch sort {
	case SortTop:
		return "score"
	case SortActive:
		return "last_activity_at"
	default:
		return "created_at"
	}
}

// CategoryStats counts the live threads in each category and finds its latest
// activity.
func (r *Repository) CategoryStats(ctx context.Context) (map[string]Category, error) {
	cursor, err := r.threads.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"deleted": false}}},
		{{Key: "$group", Value: bson.M{
			"_id":   "$category",
			"count": bson.M{"$sum": 1},
			"last":  bson.M{"$max": "$last_activity_at"},
		}}},
	})
	if err != nil {
		return nil, err
	}

	var rows []struct {
		Slug  string    `bson:"_id"`
		Count int       `bson:"count"`
		Last  time.Time `bson:"last"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, err
	}

	stats := make(map[string]Category, len(rows))
	for _, row := range rows {
		last := row.Last
		stats[row.Slug] = Category{Slug: row.Slug, ThreadCount: row.Count, LastActivityAt: &last}
	}

	return stats, nil
}

func (r *Repository) UpdateThread(ctx context.Context, id bson.ObjectID, title, body string, editedAt time.Time) error {
	return updateOne(ctx, r.threads, id, bson.M{"$set": bson.M{"title": title, "body": body, "edited_at": editedAt}})
}

// DeleteThread marks a thread deleted and erases what its author wrote. A news
// discussion keeps its title, which is the article's.
func (r *Repository) DeleteThread(ctx context.Context, id bson.ObjectID, keepTitle bool) error {
	set := bson.M{"deleted": true, "body": ""}
	if !keepTitle {
		set["title"] = "[deleted]"
	}

	return updateOne(ctx, r.threads, id, bson.M{"$set": set, "$unset": bson.M{"author": ""}})
}

func (r *Repository) ModerateThread(ctx context.Context, id bson.ObjectID, req ModerateRequest) error {
	set := bson.M{}
	if req.Pinned != nil {
		set["pinned"] = *req.Pinned
	}
	if req.Locked != nil {
		set["locked"] = *req.Locked
	}
	if len(set) == 0 {
		return nil
	}

	return updateOne(ctx, r.threads, id, bson.M{"$set": set})
}

// AddReply stores reply and bumps its thread's reply count and activity time.
// The two writes aren't atomic: a crash between them leaves the count one
// short, which only affects what lists show.
func (r *Repository) AddReply(ctx context.Context, reply *Reply) error {
	res, err := r.replies.InsertOne(ctx, reply)
	if err != nil {
		return err
	}

	reply.ID = res.InsertedID.(bson.ObjectID)

	return updateOne(ctx, r.threads, reply.ThreadID, bson.M{
		"$inc": bson.M{"reply_count": 1},
		"$set": bson.M{"last_activity_at": reply.CreatedAt},
	})
}

func (r *Repository) FindReply(ctx context.Context, id bson.ObjectID) (*Reply, error) {
	return findOne[Reply](ctx, r.replies, bson.M{"_id": id})
}

// ListReplies returns up to q.Limit of a thread's replies, oldest first.
func (r *Repository) ListReplies(ctx context.Context, q ReplyQuery) ([]Reply, error) {
	filter := bson.D{{Key: "thread_id", Value: q.ThreadID}}
	if q.After != nil {
		filter = append(filter, bson.E{Key: "$or", Value: bson.A{
			bson.M{"created_at": bson.M{"$gt": q.After.Time}},
			bson.M{"created_at": q.After.Time, "_id": bson.M{"$gt": q.After.ID}},
		}})
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}}).
		SetLimit(int64(q.Limit))

	return findMany[Reply](ctx, r.replies, filter, opts)
}

func (r *Repository) UpdateReply(ctx context.Context, id bson.ObjectID, body string, editedAt time.Time) error {
	return updateOne(ctx, r.replies, id, bson.M{"$set": bson.M{"body": body, "edited_at": editedAt}})
}

// DeleteReply marks a reply deleted and erases its text and author.
func (r *Repository) DeleteReply(ctx context.Context, id bson.ObjectID) error {
	return updateOne(ctx, r.replies, id, bson.M{"$set": bson.M{"deleted": true, "body": ""}, "$unset": bson.M{"author": ""}})
}

// AddVote records v and raises its target's score, reporting whether the vote
// is new. Voting twice is a no-op.
func (r *Repository) AddVote(ctx context.Context, v Vote) (bool, error) {
	if _, err := r.votes.InsertOne(ctx, v); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return false, nil
		}
		return false, err
	}

	return true, updateOne(ctx, r.targets(v.TargetType), v.TargetID, bson.M{"$inc": bson.M{"score": 1}})
}

// RemoveVote deletes userID's vote on the target and lowers its score,
// reporting whether there was a vote.
func (r *Repository) RemoveVote(ctx context.Context, targetType string, targetID bson.ObjectID, userID string) (bool, error) {
	res, err := r.votes.DeleteOne(ctx, bson.M{"target_id": targetID, "user_id": userID})
	if err != nil || res.DeletedCount == 0 {
		return false, err
	}

	return true, updateOne(ctx, r.targets(targetType), targetID, bson.M{"$inc": bson.M{"score": -1}})
}

// Voted returns which of targetIDs userID has voted for.
func (r *Repository) Voted(ctx context.Context, userID string, targetIDs []bson.ObjectID) (map[bson.ObjectID]bool, error) {
	voted := map[bson.ObjectID]bool{}
	if userID == "" || len(targetIDs) == 0 {
		return voted, nil
	}

	votes, err := findMany[Vote](ctx, r.votes, bson.M{"user_id": userID, "target_id": bson.M{"$in": targetIDs}},
		options.Find().SetProjection(bson.M{"target_id": 1}))
	if err != nil {
		return nil, err
	}

	for _, v := range votes {
		voted[v.TargetID] = true
	}

	return voted, nil
}

func (r *Repository) targets(targetType string) *mongo.Collection {
	if targetType == targetReply {
		return r.replies
	}

	return r.threads
}

func findOne[T any](ctx context.Context, coll *mongo.Collection, filter any) (*T, error) {
	var v T

	err := coll.FindOne(ctx, filter).Decode(&v)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return &v, nil
}

func findMany[T any](ctx context.Context, coll *mongo.Collection, filter any, opts ...options.Lister[options.FindOptions]) ([]T, error) {
	cursor, err := coll.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}

	items := []T{}
	if err := cursor.All(ctx, &items); err != nil {
		return nil, err
	}

	return items, nil
}

func updateOne(ctx context.Context, coll *mongo.Collection, id bson.ObjectID, update any) error {
	res, err := coll.UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}

	return nil
}
