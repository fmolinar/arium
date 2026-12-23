package user

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/email"
	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/internal/turnstile"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrAlreadyVerified    = errors.New("email already verified")
	// ErrHuman means the Turnstile answer was rejected; ErrHumanUnavailable
	// that Cloudflare couldn't be asked, in which case the request is refused
	// rather than let through.
	ErrHuman            = errors.New("turnstile check failed")
	ErrHumanUnavailable = errors.New("turnstile unavailable")
)

// Turnstile actions: each form's widget is rendered with one, and an answer
// only counts for the form it was solved on. The frontend uses the same names.
const (
	ActionSignup        = "signup"
	ActionPasswordReset = "password_reset"
)

// sendTimeout bounds an email send, which runs after the response.
const sendTimeout = 30 * time.Second

type Service struct {
	repo   *Repository
	tokens *TokenStore
	cfg    config.Config
	mailer email.Sender
	human  turnstile.Verifier
}

func NewService(repo *Repository, tokens *TokenStore, cfg config.Config, mailer email.Sender, human turnstile.Verifier) *Service {
	return &Service{repo: repo, tokens: tokens, cfg: cfg, mailer: mailer, human: human}
}

// Config is what the frontend needs for the sign-up and password pages.
func (s *Service) Config() ConfigResponse {
	return ConfigResponse{TurnstileSiteKey: s.cfg.TurnstileSiteKey}
}

// Register creates a plain user, signs them in and emails a verification
// link. remoteIP is passed to Turnstile.
func (s *Service) Register(ctx context.Context, req RegisterRequest, remoteIP string) (*AuthResponse, error) {
	if err := s.checkHuman(ctx, req.TurnstileToken, remoteIP, ActionSignup); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	u := &User{
		Name:         req.Name,
		Email:        req.Email,
		PasswordHash: string(hash),
		Role:         RoleUser,
	}

	if err := s.repo.Create(ctx, u); err != nil {
		return nil, err
	}

	if err := s.sendVerification(ctx, u); err != nil {
		// The account works; the user can ask for another link.
		slog.ErrorContext(ctx, "issue verification token", "error", err)
	}

	return s.authResponse(u)
}

// ResendVerification emails the signed-in user a new verification link.
func (s *Service) ResendVerification(ctx context.Context, id string) error {
	u, err := s.Profile(ctx, id)
	if err != nil {
		return err
	}
	if u.EmailVerified {
		return ErrAlreadyVerified
	}

	return s.sendVerification(ctx, u)
}

// VerifyEmail marks the account behind token verified and returns it.
func (s *Service) VerifyEmail(ctx context.Context, token string) (*User, error) {
	id, err := s.tokens.Consume(ctx, token, PurposeVerifyEmail)
	if err != nil {
		return nil, err
	}

	if err := s.repo.SetEmailVerified(ctx, id); err != nil {
		return nil, err
	}

	return s.repo.FindByID(ctx, id)
}

// ForgotPassword emails a reset link if req.Email has an account. It reports
// success either way, so it can't be used to find out who has an account.
func (s *Service) ForgotPassword(ctx context.Context, req ForgotPasswordRequest, remoteIP string) error {
	if err := s.checkHuman(ctx, req.TurnstileToken, remoteIP, ActionPasswordReset); err != nil {
		return err
	}

	u, err := s.repo.FindByEmail(ctx, req.Email)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	token, err := s.tokens.Issue(ctx, u.ID, PurposeResetPassword, resetTokenTTL)
	if err != nil {
		return err
	}

	s.sendLater(ctx, resetMessage(u, s.link("/reset-password", token)))

	return nil
}

// ResetPassword sets a new password for the account behind token and signs
// the user in. Tokens issued before it are revoked.
func (s *Service) ResetPassword(ctx context.Context, req ResetPasswordRequest) (*AuthResponse, error) {
	id, err := s.tokens.Consume(ctx, req.Token, PurposeResetPassword)
	if err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	if err := s.repo.SetPassword(ctx, id, string(hash)); err != nil {
		return nil, err
	}

	// The reset proves the inbox, so a pending verification link is moot.
	if err := s.tokens.Revoke(ctx, id, PurposeVerifyEmail); err != nil {
		slog.ErrorContext(ctx, "revoke verification tokens", "error", err)
	}

	u, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return s.authResponse(u)
}

func (s *Service) sendVerification(ctx context.Context, u *User) error {
	token, err := s.tokens.Issue(ctx, u.ID, PurposeVerifyEmail, verifyTokenTTL)
	if err != nil {
		return err
	}

	s.sendLater(ctx, verifyMessage(u, s.link("/verify-email", token)))

	return nil
}

// sendLater sends msg after the request returns, so a slow provider doesn't
// delay the response and response times don't reveal whether an address has
// an account. Failures are logged.
func (s *Service) sendLater(ctx context.Context, msg email.Message) {
	ctx = context.WithoutCancel(ctx)

	go func() {
		ctx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()

		if err := s.mailer.Send(ctx, msg); err != nil {
			slog.ErrorContext(ctx, "send email", "subject", msg.Subject, "error", err)
		}
	}()
}

func (s *Service) link(path, token string) string {
	return fmt.Sprintf("%s%s?token=%s", s.cfg.FrontendURL, path, token)
}

func (s *Service) checkHuman(ctx context.Context, token, remoteIP, action string) error {
	err := s.human.Verify(ctx, token, remoteIP, action)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, turnstile.ErrFailed):
		return ErrHuman
	default:
		slog.ErrorContext(ctx, "turnstile verification", "error", err)
		return ErrHumanUnavailable
	}
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	u, err := s.repo.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidCredentials
		}

		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	return s.authResponse(u)
}

func (s *Service) Profile(ctx context.Context, id string) (*User, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrNotFound
	}

	return s.repo.FindByID(ctx, oid)
}

func (s *Service) UpdateProfile(ctx context.Context, id string, req UpdateProfileRequest) (*User, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrNotFound
	}

	if err := s.repo.UpdateName(ctx, oid, req.Name); err != nil {
		return nil, err
	}

	return s.repo.FindByID(ctx, oid)
}

// EnsureAdmin gives the account with req.Email the admin role, creating it
// from req if there is none (req.Password is ignored for an existing
// account). It reports whether it created the account. Only the admin CLI
// calls it: registration over the API always creates plain users.
func (s *Service) EnsureAdmin(ctx context.Context, req RegisterRequest) (created bool, err error) {
	req.normalize()

	u, err := s.repo.FindByEmail(ctx, req.Email)
	if err == nil {
		return false, s.repo.SetRole(ctx, u.ID, RoleAdmin)
	}
	if !errors.Is(err, ErrNotFound) {
		return false, err
	}

	if msg := req.validate(); msg != "" {
		return false, errors.New(msg)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}

	return true, s.repo.Create(ctx, &User{
		Name:          req.Name,
		Email:         req.Email,
		PasswordHash:  string(hash),
		Role:          RoleAdmin,
		EmailVerified: true,
	})
}

func (s *Service) authResponse(u *User) (*AuthResponse, error) {
	token, err := middleware.NewToken(s.cfg, u.ID.Hex(), u.Role)
	if err != nil {
		return nil, err
	}

	return &AuthResponse{Token: token, User: *u}, nil
}
