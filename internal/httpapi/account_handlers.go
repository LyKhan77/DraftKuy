package httpapi

import (
	"net/http"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
)

func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	items, err := h.acctSvc.ListActive(r.Context(), su.Workspace.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) CreateMockAccount(w http.ResponseWriter, r *http.Request) {
	if h.publisherMode != "mock" {
		WriteError(w, auth.NewError(http.StatusForbidden, "PUBLISHER_MOCK_ONLY", "Mock accounts are only allowed when PUBLISHER_MODE=mock", nil))
		return
	}
	su, _ := UserFromContext(r.Context())
	var in accounts.CreateMockInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	acc, err := h.acctSvc.CreateMock(r.Context(), su.Workspace.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, acc)
}

func (h *Handler) DisconnectAccount(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	if err := h.acctSvc.SoftDisconnect(r.Context(), su.Workspace.ID, id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
