package user

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrInvalidToken means a link's token is unknown, used or expired.
var ErrInvalidToken = errors.New("invalid or expired token")

// Token purposes and lifetimes.
const (
	PurposeVerifyEmail   = "verify_email"
	PurposeResetPassword = "reset_password"

	verifyTokenTTL = 24 * time.Hour
	resetTokenTTL  = time.Hour
)

// tokenDoc is a one-time token emailed as a link. Only its SHA-256 is
// stored, so a database leak doesn't hand out working links.
type tokenDoc struct {
	Hash      string        `bson:"_id"`
	UserID    bson.ObjectID `bson:"user_id"`
	Purpose   string        `bson:"purpose"`
	ExpiresAt time.Time     `bson:"expires_at"`
	CreatedAt time.Time     `bson:"created_at"`
}

// TokenStore keeps one-time tokens in the user_tokens collection.
type TokenStore struct {
	collection *mongo.Collection
}

func NewTokenStore(db *mongo.Database) *TokenStore {
	return &TokenStore{collection: db.Collection("user_tokens")}
}

func (s *TokenStore) EnsureIndexes(ctx context.Context) error {
	_, err := s.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		// MongoDB deletes tokens once they expire (within about a minute).
		{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
		{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "purpose", Value: 1}}},
	})

	return err
}

// Issue returns a new token for userID, replacing any earlier one with the
// same purpose, so only the latest emailed link works.
func (s *TokenStore) Issue(ctx context.Context, userID bson.ObjectID, purpose string, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	if err := s.Revoke(ctx, userID, purpose); err != nil {
		return "", err
	}

	now := time.Now().UTC()
	_, err := s.collection.InsertOne(ctx, tokenDoc{
		Hash:      hashToken(token),
		UserID:    userID,
		Purpose:   purpose,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	})
	if err != nil {
		return "", err
	}

	return token, nil
}

// Consume deletes token and returns its user, or ErrInvalidToken when it's
// unknown, for another purpose, or expired. A token works once.
func (s *TokenStore) Consume(ctx context.Context, token, purpose string) (bson.ObjectID, error) {
	if token == "" || len(token) > 128 {
		return bson.ObjectID{}, ErrInvalidToken
	}

	var doc tokenDoc
	err := s.collection.FindOneAndDelete(ctx, bson.M{
		"_id":        hashToken(token),
		"purpose":    purpose,
		"expires_at": bson.M{"$gt": time.Now().UTC()},
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return bson.ObjectID{}, ErrInvalidToken
	}
	if err != nil {
		return bson.ObjectID{}, err
	}

	return doc.UserID, nil
}

// Revoke deletes userID's tokens for purpose.
func (s *TokenStore) Revoke(ctx context.Context, userID bson.ObjectID, purpose string) error {
	_, err := s.collection.DeleteMany(ctx, bson.M{"user_id": userID, "purpose": purpose})
	return err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
