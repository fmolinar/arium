package server

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/fmolinar/arium/backend/internal/admin"
	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/forum"
	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/internal/news"
	"github.com/fmolinar/arium/backend/internal/user"
	"github.com/fmolinar/arium/backend/pkg/response"
)

type Server struct {
	httpServer *http.Server
	db         *mongo.Client
}

// New builds the API server. HTTP metrics are recorded with meter, and a
// span per request is started from tracer.
func New(cfg config.Config, db *mongo.Client, meter metric.Meter, tracer trace.TracerProvider, userHandler *user.Handler, newsHandler *news.Handler, adminHandler *admin.Handler, forumHandler *forum.Handler) *Server {
	server := &Server{
		db: db,
	}

	server.httpServer = &http.Server{
		Addr:              cfg.Address,
		Handler:           server.routes(cfg, meter, tracer, userHandler, newsHandler, adminHandler, forumHandler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return server
}

func (s *Server) routes(cfg config.Config, meter metric.Meter, tracer trace.TracerProvider, userHandler *user.Handler, newsHandler *news.Handler, adminHandler *admin.Handler, forumHandler *forum.Handler) http.Handler {
	router := chi.NewRouter()

	router.Use(middleware.Tracing(tracer))
	router.Use(middleware.Logging)
	router.Use(middleware.Metrics(meter))
	router.Use(middleware.Recoverer)
	router.Use(chimiddleware.Timeout(30 * time.Second))
	router.Use(middleware.SecurityHeaders)

	router.Use(middleware.CORS(cfg))

	router.Get("/health", s.health)

	router.Route("/api/v1", func(router chi.Router) {
		router.Mount("/users", user.Routes(userHandler, cfg))
		router.Mount("/news", news.Routes(newsHandler))
		router.Mount("/admin", admin.Routes(adminHandler, cfg))
		router.Mount("/forum", forum.Routes(forumHandler, cfg))
	})

	return router
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.Ping(ctx, nil); err != nil {
		response.JSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unhealthy",
			"error":  "database unavailable",
		})
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
	})
}

func (s *Server) ListenAndServe() error {
	return s.httpServer.ListenAndServe()
}

// Handler returns the server's HTTP handler, for use with httptest in tests.
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
