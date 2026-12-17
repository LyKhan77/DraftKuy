package httpapi

import (
	"fmt"
	"net/http"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func (h *Handler) ListTeam(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	members, invites, err := h.svc.ListTeam(r.Context(), su.Workspace.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"members":     members,
		"invitations": invites,
	})
}

func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var in auth.CreateInviteInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	inv, raw, err := h.svc.CreateInvite(r.Context(), su.Workspace.ID, su.User.ID, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{
		"invitation": inv,
		"invite_url": fmt.Sprintf("%s/invite/%s", h.appURL, raw),
	})
}

func (h *Handler) RevokeInvite(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	if err := h.svc.RevokeInvite(r.Context(), su.Workspace.ID, id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	var body struct {
		IsActive bool `json:"is_active"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	if err := h.svc.SetMemberActive(r.Context(), su.Workspace.ID, su.User.ID, id, body.IsActive); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	var in auth.AcceptInviteInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, err)
		return
	}
	su, rawSess, err := h.svc.AcceptInvite(r.Context(), token, in)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.setSessionCookie(w, rawSess)
	WriteJSON(w, http.StatusCreated, su)
}
