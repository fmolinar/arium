package admin

import (
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/middleware"
)

// Routes is the admin API, mounted under /api/v1/admin. Every route needs an
// admin's token.
func Routes(h *Handler, cfg config.Config) chi.Router {
	router := chi.NewRouter()
	router.Use(chimiddleware.NoCache)
	router.Use(middleware.Auth(cfg))
	router.Use(middleware.RequireRole(middleware.RoleAdmin))

	router.Get("/overview", h.Overview)

	return router
}
