package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/posts"
)

func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	q := r.URL.Query()
	if q.Get("view") == "calendar" {
		from, err1 := time.Parse(time.RFC3339, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339, q.Get("to"))
		if err1 != nil || err2 != nil {
			WriteError(w, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Calendar view requires valid RFC3339 from and to parameters", nil))
			return
		}
		items, err := h.postSvc.ListCalendar(r.Context(), su.Workspace.ID, from, to)
		if err != nil {
			WriteError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}

	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.postSvc.ListBoard(r.Context(), su.Workspace.ID, posts.BoardFilter{
		Status:    q.Get("status"),
		Platform:  q.Get("platform"),
		AccountID: q.Get("account_id"),
		Query:     q.Get("q"),
		Limit:     limit,
		Cursor:    q.Get("cursor"),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in posts.CreateInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.postSvc.Create(r.Context(), su.Workspace.ID, su.User.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, p)
}

func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	p, err := h.postSvc.GetByID(r.Context(), su.Workspace.ID, r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

type updatePostRequest struct {
	ExpectedUpdatedAt *time.Time          `json:"expected_updated_at"`
	Title             *string             `json:"title"`
	BaseCaption       *string             `json:"base_caption"`
	Status            *string             `json:"status"`
	ScheduledAt       *time.Time          `json:"scheduled_at"`
	BoardOrder        *int                `json:"board_order"`
	MediaIDs          *[]string           `json:"media_ids"`
	Targets           *[]posts.TargetInput `json:"targets"`
	PatchTargetsOnly  bool                `json:"patch_targets_only"`
}

func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var body updatePostRequest
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	in := posts.UpdateInput{
		ExpectedUpdatedAt: body.ExpectedUpdatedAt,
		Title:             body.Title,
		BaseCaption:       body.BaseCaption,
		Status:            body.Status,
		ScheduledAt:       body.ScheduledAt,
		BoardOrder:        body.BoardOrder,
	}
	if body.MediaIDs != nil {
		in.ReplaceMedia = true
		in.MediaIDs = *body.MediaIDs
	}
	if body.Targets != nil {
		in.Targets = *body.Targets
		in.ReplaceTargets = !body.PatchTargetsOnly
	}

	p, err := h.postSvc.Update(r.Context(), su.Workspace.ID, r.PathValue("id"), in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	if err := h.postSvc.Delete(r.Context(), su.Workspace.ID, r.PathValue("id")); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DuplicatePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	p, err := h.postSvc.Duplicate(r.Context(), su.Workspace.ID, su.User.ID, r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, p)
}
