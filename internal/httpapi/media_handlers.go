package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/media"
)

func (h *Handler) ListMedia(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.mediaSvc.List(r.Context(), su.Workspace.ID, q.Get("purpose"), q.Get("kind"), limit, q.Get("cursor"))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) UploadMedia(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		WriteError(w, auth.NewError(http.StatusBadRequest, "INVALID_MULTIPART", "Expected multipart/form-data upload", nil))
		return
	}

	purpose := strings.TrimSpace(r.URL.Query().Get("purpose"))
	var meta media.VideoClientMeta
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			WriteError(w, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_MEDIA_REQUIRED", "Missing file field in multipart upload", nil))
			return
		}
		if err != nil {
			WriteError(w, auth.NewError(http.StatusBadRequest, "INVALID_MULTIPART", "Malformed multipart stream", nil))
			return
		}
		name := part.FormName()
		if name == "file" {
			asset, err := h.mediaSvc.UploadStream(r.Context(), su.Workspace.ID, su.User.ID, part.FileName(), purpose, meta, part)
			_ = part.Close()
			if err != nil {
				WriteError(w, err)
				return
			}
			WriteJSON(w, http.StatusCreated, asset)
			return
		}

		valBytes, _ := io.ReadAll(io.LimitReader(part, 128))
		_ = part.Close()
		val := strings.TrimSpace(string(valBytes))
		switch name {
		case "purpose":
			if val != "" {
				purpose = val
			}
		case "width":
			if v, convErr := strconv.Atoi(val); convErr == nil {
				meta.Width = &v
			}
		case "height":
			if v, convErr := strconv.Atoi(val); convErr == nil {
				meta.Height = &v
			}
		case "duration_ms":
			if v, convErr := strconv.Atoi(val); convErr == nil {
				meta.DurationMS = &v
			}
		}
	}
}

func (h *Handler) DeleteMedia(w http.ResponseWriter, r *http.Request) {
	su, _ := UserFromContext(r.Context())
	id := r.PathValue("id")
	if err := h.mediaSvc.Delete(r.Context(), su.Workspace.ID, id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ServeLocalMedia(w http.ResponseWriter, r *http.Request) {
	if h.localStore == nil {
		http.NotFound(w, r)
		return
	}
	key := r.PathValue("path")
	q := r.URL.Query()
	if !h.localStore.VerifySignedURL(key, q.Get("exp"), q.Get("sig"), time.Now().UTC()) {
		WriteError(w, auth.NewError(http.StatusForbidden, "MEDIA_URL_INVALID", "Invalid or expired media URL", nil))
		return
	}
	rc, info, err := h.localStore.Open(r.Context(), key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		WriteError(w, err)
		return
	}
	defer rc.Close()

	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, info.Name(), info.ModTime(), rc)
}
