package forum

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/pkg/response"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Categories serves GET /api/v1/forum/categories.
func (h *Handler) Categories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.service.Categories(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{"items": categories})
}

// ListThreads serves GET /api/v1/forum/threads?category=&sort=&limit=&cursor=.
func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	q := ThreadQuery{Category: params.Get("category"), Sort: params.Get("sort")}

	if q.Category != "" && !slices.Contains(Categories, q.Category) {
		response.Error(w, http.StatusBadRequest, "category must be one of "+strings.Join(Categories, ", "))
		return
	}
	if q.Sort == "" {
		q.Sort = SortActive
	}
	if !slices.Contains(Sorts, q.Sort) {
		response.Error(w, http.StatusBadRequest, "sort must be one of "+strings.Join(Sorts, ", "))
		return
	}

	var msg string
	if q.Limit, q.After, msg = pageParams(r, q.Sort); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	page, err := h.service.ListThreads(r.Context(), viewer(r), q)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, page)
}

// GetThread serves GET /api/v1/forum/threads/{id}.
func (h *Handler) GetThread(w http.ResponseWriter, r *http.Request) {
	t, err := h.service.Thread(r.Context(), viewer(r), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, t)
}

// ListReplies serves GET /api/v1/forum/threads/{id}/replies?limit=&cursor=.
func (h *Handler) ListReplies(w http.ResponseWriter, r *http.Request) {
	id, err := bson.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}

	q := ReplyQuery{ThreadID: id}

	var msg string
	if q.Limit, q.After, msg = pageParams(r, sortReplies); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	page, err := h.service.Replies(r.Context(), viewer(r), q)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, page)
}

// GetArticle serves GET /api/v1/forum/articles/{articleID}.
func (h *Handler) GetArticle(w http.ResponseWriter, r *http.Request) {
	d, err := h.service.ArticleDiscussion(r.Context(), viewer(r), chi.URLParam(r, "articleID"))
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, d)
}

// CreateThread serves POST /api/v1/forum/threads.
func (h *Handler) CreateThread(w http.ResponseWriter, r *http.Request) {
	var req CreateThreadRequest
	if !decode(w, r, &req) {
		return
	}
	req.normalize()
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	t, err := h.service.CreateThread(r.Context(), viewer(r), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, t)
}

// UpdateThread serves PATCH /api/v1/forum/threads/{id}.
func (h *Handler) UpdateThread(w http.ResponseWriter, r *http.Request) {
	var req UpdateThreadRequest
	if !decode(w, r, &req) {
		return
	}
	req.normalize()
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return
	}

	t, err := h.service.UpdateThread(r.Context(), viewer(r), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, t)
}

// DeleteThread serves DELETE /api/v1/forum/threads/{id}.
func (h *Handler) DeleteThread(w http.ResponseWriter, r *http.Request) {
	if err := h.service.DeleteThread(r.Context(), viewer(r), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ModerateThread serves PATCH /api/v1/forum/threads/{id}/moderation.
func (h *Handler) ModerateThread(w http.ResponseWriter, r *http.Request) {
	var req ModerateRequest
	if !decode(w, r, &req) {
		return
	}

	t, err := h.service.Moderate(r.Context(), viewer(r), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	slog.InfoContext(r.Context(), "forum thread moderated",
		"thread_id", t.ID.Hex(), "moderator_id", viewer(r), "pinned", t.Pinned, "locked", t.Locked)

	response.JSON(w, http.StatusOK, t)
}

// CreateReply serves POST /api/v1/forum/threads/{id}/replies.
func (h *Handler) CreateReply(w http.ResponseWriter, r *http.Request) {
	var req ReplyRequest
	if !decodeReply(w, r, &req) {
		return
	}

	reply, err := h.service.Reply(r.Context(), viewer(r), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, reply)
}

// ReplyToArticle serves POST /api/v1/forum/articles/{articleID}/replies.
func (h *Handler) ReplyToArticle(w http.ResponseWriter, r *http.Request) {
	var req ReplyRequest
	if !decodeReply(w, r, &req) {
		return
	}

	result, err := h.service.ReplyToArticle(r.Context(), viewer(r), chi.URLParam(r, "articleID"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, result)
}

// UpdateReply serves PATCH /api/v1/forum/replies/{id}.
func (h *Handler) UpdateReply(w http.ResponseWriter, r *http.Request) {
	var req ReplyRequest
	if !decodeReply(w, r, &req) {
		return
	}

	reply, err := h.service.UpdateReply(r.Context(), viewer(r), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, reply)
}

// DeleteReply serves DELETE /api/v1/forum/replies/{id}.
func (h *Handler) DeleteReply(w http.ResponseWriter, r *http.Request) {
	if err := h.service.DeleteReply(r.Context(), viewer(r), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// VoteThread serves PUT (vote) and DELETE (unvote) /api/v1/forum/threads/{id}/vote.
func (h *Handler) VoteThread(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.VoteThread(r.Context(), viewer(r), chi.URLParam(r, "id"), r.Method == http.MethodPut)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

// VoteReply serves PUT (vote) and DELETE (unvote) /api/v1/forum/replies/{id}/vote.
func (h *Handler) VoteReply(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.VoteReply(r.Context(), viewer(r), chi.URLParam(r, "id"), r.Method == http.MethodPut)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

// fail maps a service error to a response. Unexpected errors are logged and
// reported as a 500 without details.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, ErrUnverified):
		response.Error(w, http.StatusForbidden, "confirm your email address to post and vote")
	case errors.Is(err, ErrLocked):
		response.Error(w, http.StatusConflict, "thread is locked")
	case errors.Is(err, ErrEditExpired):
		response.Error(w, http.StatusConflict, "posts can only be edited for 15 minutes")
	case errors.Is(err, ErrNotDiscussion):
		response.Error(w, http.StatusConflict, "news discussions can't be edited")
	case errors.Is(err, ErrOwnPost):
		response.Error(w, http.StatusBadRequest, "you can't vote for your own post")
	default:
		slog.ErrorContext(r.Context(), "forum request failed", "error", err)
		response.Error(w, http.StatusInternalServerError, "internal error")
	}
}

// viewer is the signed-in user's ID, or "" for a visitor.
func viewer(r *http.Request) string {
	id, _ := middleware.UserID(r.Context())
	return id
}

// pageParams reads limit and cursor, returning an error message for the client
// when one is invalid.
func pageParams(r *http.Request, sort string) (int, *Cursor, string) {
	params := r.URL.Query()
	limit := defaultLimit

	if v := params.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return 0, nil, "limit must be between 1 and 100"
		}
		limit = n
	}

	if v := params.Get("cursor"); v != "" {
		c, err := DecodeCursor(v, sort)
		if err != nil {
			return 0, nil, "invalid cursor"
		}
		return limit, &c, ""
	}

	return limit, nil, ""
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return false
	}

	return true
}

func decodeReply(w http.ResponseWriter, r *http.Request, req *ReplyRequest) bool {
	if !decode(w, r, req) {
		return false
	}

	req.normalize()
	if msg := req.validate(); msg != "" {
		response.Error(w, http.StatusBadRequest, msg)
		return false
	}

	return true
}
