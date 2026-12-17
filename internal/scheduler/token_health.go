package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/notifier"
)

const (
	tokenHealthInterval = 6 * time.Hour
	tokenExpiringWindow = 7 * 24 * time.Hour
	autoRefreshWindow   = 24 * time.Hour
)

func (w *Worker) CheckTokenHealth(ctx context.Context) error {
	rows, err := w.pool.Query(ctx,
		`SELECT id, workspace_id, platform, username, access_token_enc, refresh_token_enc, token_expires_at, health_status
		 FROM social_accounts
		 WHERE disconnected_at IS NULL AND is_mock = FALSE AND token_expires_at IS NOT NULL`,
	)
	if err != nil {
		return err
	}

	type acctRow struct {
		id, workspaceID, platform, username, healthStatus string
		accessEnc, refreshEnc                             []byte
		expiresAt                                         time.Time
	}
	var list []acctRow
	for rows.Next() {
		var r acctRow
		if err := rows.Scan(&r.id, &r.workspaceID, &r.platform, &r.username, &r.accessEnc, &r.refreshEnc, &r.expiresAt, &r.healthStatus); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	now := time.Now().UTC()
	for _, r := range list {
		var refreshCred string
		if len(r.refreshEnc) > 0 && len(w.encKey) == 32 {
			if dec, err := auth.Decrypt(w.encKey, r.refreshEnc); err == nil {
				refreshCred = string(dec)
			}
		}
		if refreshCred == "" && r.platform == "instagram" && len(r.accessEnc) > 0 && len(w.encKey) == 32 {
			if dec, err := auth.Decrypt(w.encKey, r.accessEnc); err == nil {
				refreshCred = string(dec)
			}
		}

		// Auto-refresh proactively within 24h of expiry (or on recently expired tokens if refresh succeeds)
		if !r.expiresAt.After(now.Add(autoRefreshWindow)) && refreshCred != "" {
			if ad := w.adapters[r.platform]; ad != nil {
				nextToks, rErr := ad.RefreshToken(ctx, refreshCred)
				if rErr == nil && nextToks.AccessToken != "" && len(w.encKey) == 32 {
					accEnc, _ := auth.Encrypt(w.encKey, []byte(nextToks.AccessToken))
					var refEnc []byte
					if nextToks.RefreshToken != "" {
						refEnc, _ = auth.Encrypt(w.encKey, []byte(nextToks.RefreshToken))
					}
					if _, uErr := w.pool.Exec(ctx,
						`UPDATE social_accounts
						 SET access_token_enc = $2,
						     refresh_token_enc = COALESCE($3, refresh_token_enc),
						     token_expires_at = $4,
						     health_status = 'active',
						     last_error = NULL,
						     updated_at = NOW()
						 WHERE id = $1`,
						r.id, accEnc, refEnc, nextToks.ExpiresAt,
					); uErr != nil {
						log.Printf("scheduler token auto-refresh update error (%s): %v", r.id, uErr)
					}
					continue
				}
			}
		}

		if !r.expiresAt.After(now) {
			if r.healthStatus != "reconnect_required" {
				_, _ = w.pool.Exec(ctx,
					`UPDATE social_accounts SET health_status = 'reconnect_required', last_error = 'Access token expired', updated_at = NOW() WHERE id = $1`,
					r.id,
				)
			}
			if w.notifSvc != nil {
				_ = w.notifSvc.NotifyDeduplicated(ctx, r.workspaceID, notifier.Event{
					Kind:      "token_reconnect_required",
					TitleKey:  "notifTokenReconnectRequired",
					Platform:  r.platform,
					Username:  r.username,
					AccountID: r.id,
					DedupeKey: "token_reconnect:" + r.id,
				}, 24*time.Hour)
			}
			continue
		}

		if !r.expiresAt.After(now.Add(tokenExpiringWindow)) {
			if r.healthStatus != "expiring_soon" {
				_, _ = w.pool.Exec(ctx,
					`UPDATE social_accounts SET health_status = 'expiring_soon', updated_at = NOW() WHERE id = $1`,
					r.id,
				)
			}
			if w.notifSvc != nil {
				_ = w.notifSvc.NotifyDeduplicated(ctx, r.workspaceID, notifier.Event{
					Kind:      "token_expiring",
					TitleKey:  "notifTokenExpiring",
					Platform:  r.platform,
					Username:  r.username,
					AccountID: r.id,
					DedupeKey: "token_expiring:" + r.id,
				}, 24*time.Hour)
			}
		}
	}
	return nil
}
