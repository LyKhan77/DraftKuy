package notifier

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	Kind         string `json:"kind"` // publish_failed | missed_schedule | token_expiring | token_reconnect_required
	TitleKey     string `json:"title_key"`
	PostID       string `json:"post_id,omitempty"`
	PostTitle    string `json:"post_title,omitempty"`
	Platform     string `json:"platform,omitempty"`
	Username     string `json:"username,omitempty"`
	AccountID    string `json:"account_id,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
	DedupeKey    string `json:"dedupe_key,omitempty"`
}

type Notification struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspace_id"`
	Kind        string          `json:"kind"`
	TitleKey    string          `json:"title_key"`
	Payload     json.RawMessage `json:"payload"`
	IsRead      bool            `json:"is_read"`
	CreatedAt   time.Time       `json:"created_at"`
}

type NotificationPage struct {
	Items       []Notification `json:"items"`
	UnreadCount int            `json:"unread_count"`
	NextCursor  string         `json:"next_cursor,omitempty"`
}

type WebhookTestInput struct {
	TelegramBotToken  *string `json:"telegram_bot_token"`
	TelegramChatID    *string `json:"telegram_chat_id"`
	DiscordWebhookURL *string `json:"discord_webhook_url"`
}

type WebhookTestResult struct {
	TelegramOK    bool   `json:"telegram_ok"`
	TelegramError string `json:"telegram_error,omitempty"`
	DiscordOK     bool   `json:"discord_ok"`
	DiscordError  string `json:"discord_error,omitempty"`
}

type Service struct {
	pool            *pgxpool.Pool
	encKey          []byte
	appURL          string
	telegramAPIBase string
	client          *http.Client
}

func NewService(pool *pgxpool.Pool, encKey []byte, appURL string) *Service {
	return &Service{
		pool:            pool,
		encKey:          append([]byte(nil), encKey...),
		appURL:          strings.TrimRight(strings.TrimSpace(appURL), "/"),
		telegramAPIBase: "https://api.telegram.org",
		client:          &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *Service) SetTelegramAPIBase(base string) {
	s.telegramAPIBase = strings.TrimRight(strings.TrimSpace(base), "/")
}

func (s *Service) Notify(ctx context.Context, workspaceID string, ev Event) error {
	payloadBytes, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO notifications (workspace_id, kind, title_key, payload) VALUES ($1, $2, $3, $4::jsonb)`,
		workspaceID, ev.Kind, ev.TitleKey, string(payloadBytes),
	); err != nil {
		return err
	}
	s.dispatchWorkspaceWebhooks(ctx, workspaceID, ev)
	return nil
}

func (s *Service) NotifyDeduplicated(ctx context.Context, workspaceID string, ev Event, window time.Duration) error {
	if ev.DedupeKey != "" && window > 0 {
		var exists bool
		err := s.pool.QueryRow(ctx,
			`SELECT EXISTS(
			    SELECT 1 FROM notifications
			    WHERE workspace_id = $1 AND kind = $2
			      AND payload->>'dedupe_key' = $3
			      AND created_at > $4
			)`,
			workspaceID, ev.Kind, ev.DedupeKey, time.Now().UTC().Add(-window),
		).Scan(&exists)
		if err == nil && exists {
			return nil
		}
	}
	return s.Notify(ctx, workspaceID, ev)
}

func (s *Service) loadWorkspaceWebhookCreds(ctx context.Context, workspaceID string) (wsName, tgToken, tgChat, discordURL string) {
	var tgEnc, discEnc []byte
	var chatPtr *string
	err := s.pool.QueryRow(ctx,
		`SELECT name, telegram_bot_token_enc, telegram_chat_id, discord_webhook_url_enc FROM workspaces WHERE id = $1`,
		workspaceID,
	).Scan(&wsName, &tgEnc, &chatPtr, &discEnc)
	if err != nil {
		return "", "", "", ""
	}
	if chatPtr != nil {
		tgChat = *chatPtr
	}
	if len(s.encKey) == 32 && len(tgEnc) > 0 {
		if b, decErr := auth.Decrypt(s.encKey, tgEnc); decErr == nil {
			tgToken = string(b)
		}
	}
	if len(s.encKey) == 32 && len(discEnc) > 0 {
		if b, decErr := auth.Decrypt(s.encKey, discEnc); decErr == nil {
			discordURL = string(b)
		}
	}
	return wsName, tgToken, tgChat, discordURL
}

func (s *Service) formatEventText(wsName string, ev Event) (headline, detail, link string) {
	switch ev.Kind {
	case "missed_schedule":
		headline = "Jadwal Terlewat (>2 jam)"
	case "token_expiring":
		headline = "Token Sosmed Hampir Kedaluwarsa"
	case "token_reconnect_required":
		headline = "Koneksi Akun Sosmed Perlu Login Ulang"
	default:
		headline = "Gagal Publikasi Konten"
	}
	target := strings.TrimSpace(strings.ToUpper(ev.Platform) + " " + ev.Username)
	if target == "" {
		target = "Workspace"
	}
	if ev.PostID != "" && s.appURL != "" {
		link = fmt.Sprintf("%s/composer/%s", s.appURL, ev.PostID)
	}
	parts := []string{
		fmt.Sprintf("[%s] %s", wsName, headline),
		fmt.Sprintf("Target: %s", target),
	}
	if ev.PostTitle != "" {
		parts = append(parts, fmt.Sprintf("Draf: %s", ev.PostTitle))
	}
	if ev.ErrorCode != "" {
		parts = append(parts, fmt.Sprintf("Kode: %s", ev.ErrorCode))
	}
	if link != "" {
		parts = append(parts, fmt.Sprintf("Editor: %s", link))
	}
	return headline, strings.Join(parts, "\n"), link
}

func (s *Service) dispatchWorkspaceWebhooks(ctx context.Context, workspaceID string, ev Event) {
	wsName, tgToken, tgChat, discordURL := s.loadWorkspaceWebhookCreds(ctx, workspaceID)
	if tgToken != "" && tgChat != "" {
		_ = s.sendTelegram(ctx, tgToken, tgChat, wsName, ev)
	}
	if discordURL != "" {
		_ = s.sendDiscord(ctx, discordURL, wsName, ev)
	}
}

func (s *Service) TestWebhook(ctx context.Context, workspaceID string, in WebhookTestInput) (*WebhookTestResult, error) {
	wsName, tgToken, tgChat, discordURL := s.loadWorkspaceWebhookCreds(ctx, workspaceID)
	if in.TelegramBotToken != nil && strings.TrimSpace(*in.TelegramBotToken) != "" {
		tgToken = strings.TrimSpace(*in.TelegramBotToken)
	}
	if in.TelegramChatID != nil && strings.TrimSpace(*in.TelegramChatID) != "" {
		tgChat = strings.TrimSpace(*in.TelegramChatID)
	}
	if in.DiscordWebhookURL != nil && strings.TrimSpace(*in.DiscordWebhookURL) != "" {
		discordURL = strings.TrimSpace(*in.DiscordWebhookURL)
	}

	ev := Event{
		Kind:      "publish_failed",
		TitleKey:  "notifTestWebhook",
		PostTitle: "DraftKuy Webhook Test",
		Platform:  "x",
		Username:  "@draftkuy",
		ErrorCode: "TEST_PING",
	}
	res := &WebhookTestResult{}
	if tgToken != "" && tgChat != "" {
		if err := s.sendTelegram(ctx, tgToken, tgChat, wsName, ev); err != nil {
			res.TelegramError = err.Error()
		} else {
			res.TelegramOK = true
		}
	}
	if discordURL != "" {
		if err := s.sendDiscord(ctx, discordURL, wsName, ev); err != nil {
			res.DiscordError = err.Error()
		} else {
			res.DiscordOK = true
		}
	}
	return res, nil
}

func (s *Service) sendTelegram(ctx context.Context, botToken, chatID, wsName string, ev Event) error {
	_, bodyText, _ := s.formatEventText(wsName, ev)
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", s.telegramAPIBase, url.PathEscape(botToken))
	payload, _ := json.Marshal(map[string]any{
		"chat_id":                  chatID,
		"text":                     bodyText,
		"disable_web_page_preview": true,
	})
	return s.postJSONWithRetry(ctx, endpoint, payload)
}

func (s *Service) sendDiscord(ctx context.Context, webhookURL, wsName string, ev Event) error {
	headline, desc, link := s.formatEventText(wsName, ev)
	color := 0xFF5C93
	if ev.Kind == "missed_schedule" || ev.Kind == "token_expiring" {
		color = 0xF5B942
	}
	embed := map[string]any{
		"title":       headline,
		"description": desc,
		"color":       color,
	}
	if link != "" {
		embed["url"] = link
	}
	payload, _ := json.Marshal(map[string]any{
		"embeds": []any{embed},
	})
	return s.postJSONWithRetry(ctx, webhookURL, payload)
}

func (s *Service) postJSONWithRetry(ctx context.Context, targetURL string, payload []byte) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
			if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				return lastErr
			}
		} else {
			lastErr = err
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	return lastErr
}

func (s *Service) List(ctx context.Context, workspaceID string, limit int, cursor string) (*NotificationPage, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var unread int
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE workspace_id = $1 AND is_read = FALSE`,
		workspaceID,
	).Scan(&unread); err != nil {
		return nil, err
	}

	args := []any{workspaceID}
	cond := "workspace_id = $1"
	if cursor != "" {
		if ts, id, ok := decodeNotifCursor(cursor); ok {
			args = append(args, ts, id)
			cond += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
		}
	}
	args = append(args, limit+1)
	rows, err := s.pool.Query(ctx,
		fmt.Sprintf(
			`SELECT id, workspace_id, kind, title_key, payload, is_read, created_at
			 FROM notifications
			 WHERE %s
			 ORDER BY created_at DESC, id DESC
			 LIMIT $%d`,
			cond, len(args),
		),
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		var raw []byte
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.Kind, &n.TitleKey, &raw, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, err
		}
		n.Payload = json.RawMessage(raw)
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + last.ID))
	}
	return &NotificationPage{Items: items, UnreadCount: unread, NextCursor: nextCursor}, nil
}

func decodeNotifCursor(raw string) (time.Time, string, bool) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, "", false
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", false
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", false
	}
	return ts, parts[1], true
}

func (s *Service) MarkAllRead(ctx context.Context, workspaceID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE notifications SET is_read = TRUE WHERE workspace_id = $1 AND is_read = FALSE`, workspaceID)
	return err
}
