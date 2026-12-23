package admin

import (
	"context"
	"net/http"

	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/internal/user"
	"github.com/fmolinar/arium/backend/pkg/response"
)

// Profiles looks up the stored user, so a demoted admin loses access as soon
// as their role changes rather than when their 24-hour token expires.
type Profiles interface {
	Profile(ctx context.Context, id string) (*user.User, error)
}

type Handler struct {
	service  *Service
	profiles Profiles
}

func NewHandler(service *Service, profiles Profiles) *Handler {
	return &Handler{service: service, profiles: profiles}
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())

	u, err := h.profiles.Profile(r.Context(), userID)
	if err != nil || u.Role != user.RoleAdmin {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	response.JSON(w, http.StatusOK, h.service.Overview(r.Context()))
}
