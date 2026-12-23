package user

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/pkg/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.normalize()
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	result, err := h.service.Register(r.Context(), req, middleware.ClientIP(r))
	if err != nil {
		if errors.Is(err, ErrEmailTaken) {
			response.Error(w, http.StatusConflict, "email already registered")
			return
		}
		if humanError(w, err) {
			return
		}

		response.Error(w, http.StatusInternalServerError, "failed to register user")
		return
	}

	response.JSON(w, http.StatusCreated, result)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.normalize()

	result, err := h.service.Login(r.Context(), req)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	u, err := h.service.Profile(r.Context(), userID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "user not found")
		return
	}

	response.JSON(w, http.StatusOK, u)
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.normalize()
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	u, err := h.service.UpdateProfile(r.Context(), userID, req)
	if err != nil {
		response.Error(w, http.StatusNotFound, "user not found")
		return
	}

	response.JSON(w, http.StatusOK, u)
}

// Config serves GET /api/v1/users/config.
func (h *Handler) Config(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, h.service.Config())
}

// ResendVerification serves POST /api/v1/users/me/verification.
func (h *Handler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())

	switch err := h.service.ResendVerification(r.Context(), userID); {
	case err == nil:
		w.WriteHeader(http.StatusAccepted)
	case errors.Is(err, ErrAlreadyVerified):
		response.Error(w, http.StatusConflict, "email already verified")
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "user not found")
	default:
		response.Error(w, http.StatusInternalServerError, "failed to send verification email")
	}
}

// VerifyEmail serves POST /api/v1/users/verify-email.
func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	u, err := h.service.VerifyEmail(r.Context(), req.Token)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			response.Error(w, http.StatusBadRequest, "this link is invalid or has expired")
			return
		}

		response.Error(w, http.StatusInternalServerError, "failed to verify email")
		return
	}

	response.JSON(w, http.StatusOK, u)
}

// ForgotPassword serves POST /api/v1/users/forgot-password. It answers 202
// whether or not the address has an account.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.normalize()
	if req.Email == "" {
		response.Error(w, http.StatusBadRequest, "email is required")
		return
	}

	if err := h.service.ForgotPassword(r.Context(), req, middleware.ClientIP(r)); err != nil {
		if humanError(w, err) {
			return
		}

		response.Error(w, http.StatusInternalServerError, "failed to start password reset")
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

// ResetPassword serves POST /api/v1/users/reset-password and signs the user in.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	result, err := h.service.ResetPassword(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			response.Error(w, http.StatusBadRequest, "this link is invalid or has expired")
			return
		}

		response.Error(w, http.StatusInternalServerError, "failed to reset password")
		return
	}

	response.JSON(w, http.StatusOK, result)
}

// humanError answers a failed Turnstile check and reports whether err was one.
func humanError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrHuman):
		response.Error(w, http.StatusBadRequest, "human verification failed, try again")
	case errors.Is(err, ErrHumanUnavailable):
		response.Error(w, http.StatusServiceUnavailable, "human verification is unavailable, try again later")
	default:
		return false
	}

	return true
}
