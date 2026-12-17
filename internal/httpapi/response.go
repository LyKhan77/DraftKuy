package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/draftkuy/draftkuy/internal/auth"
)

type apiErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Meta    map[string]any `json:"meta,omitempty"`
	Issues  any            `json:"issues,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, err error) {
	var appErr *auth.AppError
	if errors.As(err, &appErr) {
		WriteJSON(w, appErr.HTTPStatus, map[string]any{
			"error": apiErrorBody{
				Code:    appErr.Code,
				Message: appErr.Message,
				Meta:    appErr.Meta,
				Issues:  appErr.Issues,
			},
		})
		return
	}
	WriteJSON(w, http.StatusInternalServerError, map[string]any{
		"error": apiErrorBody{
			Code:    "INTERNAL_ERROR",
			Message: "Unexpected server error",
		},
	})
}

func DecodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return auth.NewError(http.StatusBadRequest, "INVALID_JSON", "Invalid JSON request body", nil)
	}
	return nil
}
