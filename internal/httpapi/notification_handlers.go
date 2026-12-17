package httpapi

import (
	"net/http"
	"strconv"

	"github.com/draftkuy/draftkuy/internal/notifier"
)

func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.notifSvc.List(r.Context(), su.Workspace.ID, limit, q.Get("cursor"))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	if err := h.notifSvc.MarkAllRead(r.Context(), su.Workspace.ID); err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) TestWebhook(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in notifier.WebhookTestInput
	if err := decodeOptionalJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.notifSvc.TestWebhook(r.Context(), su.Workspace.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
