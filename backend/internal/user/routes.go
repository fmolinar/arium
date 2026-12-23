package user

import (
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/middleware"
)

func Routes(h *Handler, cfg config.Config) chi.Router {
	router := chi.NewRouter()

	// Responses carry tokens and profiles, so nothing may cache them. Bodies
	// are a few short fields; cap them so a huge one can't tie up the decoder.
	router.Use(chimiddleware.NoCache)
	router.Use(chimiddleware.RequestSize(maxBodyBytes))

	router.Get("/config", h.Config)

	// These run bcrypt, check one-time tokens or send email, so limiting them
	// per client slows guessing, keeps a flood from pinning the CPU and stops
	// the site being used to spam inboxes.
	router.Group(func(router chi.Router) {
		router.Use(middleware.RateLimit(10, 10))

		router.Post("/register", h.Register)
		router.Post("/login", h.Login)
		router.Post("/verify-email", h.VerifyEmail)
		router.Post("/forgot-password", h.ForgotPassword)
		router.Post("/reset-password", h.ResetPassword)
	})

	router.Group(func(router chi.Router) {
		router.Use(middleware.Auth(cfg))

		router.Get("/me", h.Me)
		router.Patch("/me", h.UpdateMe)

		// Each call sends an email: a burst of 3, then one a minute.
		router.With(middleware.RateLimit(1, 3)).Post("/me/verification", h.ResendVerification)
	})

	return router
}
