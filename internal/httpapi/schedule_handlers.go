package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func decodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return auth.NewError(http.StatusBadRequest, "INVALID_JSON", "Invalid JSON request body", nil)
	}
	return nil
}

func (h *Handler) wakeWorker() {
	if h.worker != nil {
		h.worker.Wake()
	}
}

type schedulePostRequest struct {
	ScheduledAt       time.Time  `json:"scheduled_at"`
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at"`
}

func (h *Handler) SchedulePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var body schedulePostRequest
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.postSvc.Schedule(r.Context(), su.Workspace.ID, r.PathValue("id"), body.ScheduledAt, body.ExpectedUpdatedAt)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.wakeWorker()
	WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) UnschedulePost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	p, err := h.postSvc.Unschedule(r.Context(), su.Workspace.ID, r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

type publishNowRequest struct {
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at"`
}

func (h *Handler) PublishNowPost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	var body publishNowRequest
	if err := decodeOptionalJSON(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.postSvc.PublishNow(r.Context(), su.Workspace.ID, r.PathValue("id"), body.ExpectedUpdatedAt)
	if err != nil {
		WriteError(w, err)
		return
	}
	h.wakeWorker()
	WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) RetryPost(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	p, err := h.postSvc.RetryFailed(r.Context(), su.Workspace.ID, r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	h.wakeWorker()
	WriteJSON(w, http.StatusOK, p)
}
