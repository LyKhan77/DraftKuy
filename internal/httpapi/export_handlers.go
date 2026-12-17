package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type exportMediaRow struct {
	ID               string    `json:"id"`
	Purpose          string    `json:"purpose"`
	StorageDriver    string    `json:"storage_driver"`
	StorageKey       string    `json:"storage_key"`
	PublicURL        *string   `json:"public_url,omitempty"`
	OriginalFilename string    `json:"original_filename"`
	MimeType         string    `json:"mime_type"`
	MediaKind        string    `json:"media_kind"`
	SizeBytes        int64     `json:"size_bytes"`
	Width            *int      `json:"width,omitempty"`
	Height           *int      `json:"height,omitempty"`
	DurationMS       *int      `json:"duration_ms,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type exportTargetRow struct {
	ID               string          `json:"id"`
	SocialAccountID  string          `json:"social_account_id"`
	CaptionOverride  *string         `json:"caption_override,omitempty"`
	MediaIDsOverride json.RawMessage `json:"media_ids_override,omitempty"`
	PlatformOptions  json.RawMessage `json:"platform_options"`
	Status           string          `json:"status"`
	AttemptCount     int             `json:"attempt_count"`
	NextAttemptAt    *time.Time      `json:"next_attempt_at,omitempty"`
	RemotePostID     *string         `json:"remote_post_id,omitempty"`
	RemotePostURL    *string         `json:"remote_post_url,omitempty"`
	LastErrorCode    *string         `json:"last_error_code,omitempty"`
	LastErrorMessage *string         `json:"last_error_message,omitempty"`
	PostedAt         *time.Time      `json:"posted_at,omitempty"`
}

type exportLogRow struct {
	ID            string    `json:"id"`
	PostTargetID  string    `json:"post_target_id"`
	AttemptNumber int       `json:"attempt_number"`
	Outcome       string    `json:"outcome"`
	HTTPStatus    *int      `json:"http_status,omitempty"`
	ErrorCode     *string   `json:"error_code,omitempty"`
	Detail        string    `json:"detail"`
	CreatedAt     time.Time `json:"created_at"`
}

type exportPostRow struct {
	ID          string            `json:"id"`
	AuthorID    string            `json:"author_id"`
	Title       string            `json:"title"`
	BaseCaption string            `json:"base_caption"`
	Status      string            `json:"status"`
	ScheduledAt *time.Time        `json:"scheduled_at,omitempty"`
	PublishedAt *time.Time        `json:"published_at,omitempty"`
	BoardOrder  int               `json:"board_order"`
	MediaIDs    []string          `json:"media_ids"`
	Targets     []exportTargetRow `json:"targets"`
	PublishLogs []exportLogRow    `json:"publish_logs"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func (h *Handler) ExportWorkspace(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	su, _ := UserFromContext(ctx)
	wsID := su.Workspace.ID

	ws, err := h.svc.GetWorkspace(ctx, wsID)
	if err != nil {
		WriteError(w, err)
		return
	}

	type exportMember struct {
		ID        string    `json:"id"`
		Email     string    `json:"email"`
		Name      string    `json:"name"`
		Role      string    `json:"role"`
		Locale    string    `json:"locale"`
		Theme     string    `json:"theme"`
		IsActive  bool      `json:"is_active"`
		CreatedAt time.Time `json:"created_at"`
	}
	members := make([]exportMember, 0)
	mRows, err := h.pool.Query(ctx,
		`SELECT id, email, name, role, locale, theme, is_active, created_at
		 FROM users WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err != nil {
		WriteError(w, err)
		return
	}
	for mRows.Next() {
		var m exportMember
		if err := mRows.Scan(&m.ID, &m.Email, &m.Name, &m.Role, &m.Locale, &m.Theme, &m.IsActive, &m.CreatedAt); err != nil {
			mRows.Close()
			WriteError(w, err)
			return
		}
		members = append(members, m)
	}
	mRows.Close()

	type exportAccount struct {
		ID                string     `json:"id"`
		Platform          string     `json:"platform"`
		ExternalAccountID string     `json:"external_account_id"`
		Username          string     `json:"username"`
		DisplayName       string     `json:"display_name"`
		AvatarURL         *string    `json:"avatar_url,omitempty"`
		HealthStatus      string     `json:"health_status"`
		IsMock            bool       `json:"is_mock"`
		DisconnectedAt    *time.Time `json:"disconnected_at,omitempty"`
		CreatedAt         time.Time  `json:"created_at"`
	}
	socialAccounts := make([]exportAccount, 0)
	aRows, err := h.pool.Query(ctx,
		`SELECT id, platform, external_account_id, username, display_name, avatar_url, health_status, is_mock, disconnected_at, created_at
		 FROM social_accounts WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err != nil {
		WriteError(w, err)
		return
	}
	for aRows.Next() {
		var a exportAccount
		if err := aRows.Scan(&a.ID, &a.Platform, &a.ExternalAccountID, &a.Username, &a.DisplayName, &a.AvatarURL, &a.HealthStatus, &a.IsMock, &a.DisconnectedAt, &a.CreatedAt); err != nil {
			aRows.Close()
			WriteError(w, err)
			return
		}
		socialAccounts = append(socialAccounts, a)
	}
	aRows.Close()

	mediaAssets := make([]exportMediaRow, 0)
	maRows, err := h.pool.Query(ctx,
		`SELECT id, purpose, storage_driver, storage_key, public_url, original_filename, mime_type, media_kind, size_bytes, width, height, duration_ms, created_at
		 FROM media_assets WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err != nil {
		WriteError(w, err)
		return
	}
	for maRows.Next() {
		var ma exportMediaRow
		if err := maRows.Scan(&ma.ID, &ma.Purpose, &ma.StorageDriver, &ma.StorageKey, &ma.PublicURL, &ma.OriginalFilename, &ma.MimeType, &ma.MediaKind, &ma.SizeBytes, &ma.Width, &ma.Height, &ma.DurationMS, &ma.CreatedAt); err != nil {
			maRows.Close()
			WriteError(w, err)
			return
		}
		mediaAssets = append(mediaAssets, ma)
	}
	maRows.Close()

	postsList := make([]exportPostRow, 0)
	postIndex := make(map[string]int)
	pRows, err := h.pool.Query(ctx,
		`SELECT id, author_id, title, base_caption, status, scheduled_at, published_at, board_order, created_at, updated_at
		 FROM posts WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err != nil {
		WriteError(w, err)
		return
	}
	for pRows.Next() {
		var p exportPostRow
		if err := pRows.Scan(&p.ID, &p.AuthorID, &p.Title, &p.BaseCaption, &p.Status, &p.ScheduledAt, &p.PublishedAt, &p.BoardOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
			pRows.Close()
			WriteError(w, err)
			return
		}
		p.MediaIDs = make([]string, 0)
		p.Targets = make([]exportTargetRow, 0)
		p.PublishLogs = make([]exportLogRow, 0)
		postIndex[p.ID] = len(postsList)
		postsList = append(postsList, p)
	}
	pRows.Close()

	pmRows, err := h.pool.Query(ctx,
		`SELECT pm.post_id, pm.media_id
		 FROM post_media pm
		 JOIN posts p ON p.id = pm.post_id
		 WHERE p.workspace_id = $1
		 ORDER BY pm.position ASC`,
		wsID,
	)
	if err == nil {
		for pmRows.Next() {
			var pid, mid string
			if pmRows.Scan(&pid, &mid) == nil {
				if idx, ok := postIndex[pid]; ok {
					postsList[idx].MediaIDs = append(postsList[idx].MediaIDs, mid)
				}
			}
		}
		pmRows.Close()
	}

	tgtToPost := make(map[string]int)
	tRows, err := h.pool.Query(ctx,
		`SELECT id, post_id, social_account_id, caption_override, media_ids_override, platform_options,
		        status, attempt_count, next_attempt_at, remote_post_id, remote_post_url, last_error_code, last_error_message, posted_at
		 FROM post_targets WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err == nil {
		for tRows.Next() {
			var pid string
			var t exportTargetRow
			var ovrBytes, optsBytes []byte
			if tRows.Scan(&t.ID, &pid, &t.SocialAccountID, &t.CaptionOverride, &ovrBytes, &optsBytes,
				&t.Status, &t.AttemptCount, &t.NextAttemptAt, &t.RemotePostID, &t.RemotePostURL,
				&t.LastErrorCode, &t.LastErrorMessage, &t.PostedAt) == nil {
				if len(ovrBytes) > 0 {
					t.MediaIDsOverride = json.RawMessage(ovrBytes)
				}
				if len(optsBytes) > 0 {
					t.PlatformOptions = json.RawMessage(optsBytes)
				} else {
					t.PlatformOptions = json.RawMessage(`{}`)
				}
				if idx, ok := postIndex[pid]; ok {
					postsList[idx].Targets = append(postsList[idx].Targets, t)
					tgtToPost[t.ID] = idx
				}
			}
		}
		tRows.Close()
	}

	lRows, err := h.pool.Query(ctx,
		`SELECT id, post_target_id, attempt_number, outcome, http_status, error_code, detail, created_at
		 FROM publish_logs WHERE workspace_id = $1 ORDER BY created_at ASC`,
		wsID,
	)
	if err == nil {
		for lRows.Next() {
			var lg exportLogRow
			if lRows.Scan(&lg.ID, &lg.PostTargetID, &lg.AttemptNumber, &lg.Outcome, &lg.HTTPStatus, &lg.ErrorCode, &lg.Detail, &lg.CreatedAt) == nil {
				if idx, ok := tgtToPost[lg.PostTargetID]; ok {
					postsList[idx].PublishLogs = append(postsList[idx].PublishLogs, lg)
				}
			}
		}
		lRows.Close()
	}

	now := time.Now().UTC()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="draftkuy-export-%s.json"`, now.Format("20060102")))
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"schema_version":  1,
		"exported_at":     now,
		"workspace":       ws,
		"members":         members,
		"social_accounts": socialAccounts,
		"media_assets":    mediaAssets,
		"posts":           postsList,
	})
}
