package forum

import (
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/middleware"
)

// Routes is the forum API, mounted under /api/v1/forum. Reading is public;
// posting, editing, deleting and voting need a token.
func Routes(h *Handler, cfg config.Config) chi.Router {
	router := chi.NewRouter()

	// Responses depend on the viewer (their votes), so nothing may cache them.
	router.Use(chimiddleware.NoCache)
	router.Use(chimiddleware.RequestSize(maxBodyBytes))

	router.Group(func(router chi.Router) {
		router.Use(middleware.OptionalAuth(cfg))

		router.Get("/categories", h.Categories)
		router.Get("/threads", h.ListThreads)
		router.Get("/threads/{id}", h.GetThread)
		router.Get("/threads/{id}/replies", h.ListReplies)
		router.Get("/articles/{articleID}", h.GetArticle)
	})

	router.Group(func(router chi.Router) {
		router.Use(middleware.Auth(cfg))

		// Posts: a burst of 5, then one every 12 seconds per user.
		router.Group(func(router chi.Router) {
			router.Use(middleware.RateLimitUser(5, 5))

			router.Post("/threads", h.CreateThread)
			router.Post("/threads/{id}/replies", h.CreateReply)
			router.Post("/articles/{articleID}/replies", h.ReplyToArticle)
		})

		// Edits, deletes and votes are cheaper and more frequent.
		router.Group(func(router chi.Router) {
			router.Use(middleware.RateLimitUser(60, 30))

			router.Patch("/threads/{id}", h.UpdateThread)
			router.Delete("/threads/{id}", h.DeleteThread)
			router.Put("/threads/{id}/vote", h.VoteThread)
			router.Delete("/threads/{id}/vote", h.VoteThread)

			router.Patch("/replies/{id}", h.UpdateReply)
			router.Delete("/replies/{id}", h.DeleteReply)
			router.Put("/replies/{id}/vote", h.VoteReply)
			router.Delete("/replies/{id}/vote", h.VoteReply)
		})

		// Admins only; the service re-reads the role from the database.
		router.With(middleware.RequireRole(middleware.RoleAdmin)).
			Patch("/threads/{id}/moderation", h.ModerateThread)
	})

	return router
}
