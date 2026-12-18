package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/db"
	"github.com/draftkuy/draftkuy/internal/storage"
)

func makeTinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 77, B: 141, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeFakeMP4(brand string) []byte {
	b := make([]byte, 32)
	copy(b[4:8], "ftyp")
	copy(b[8:12], brand)
	return b
}

func TestDetectMediaMIME(t *testing.T) {
	pngBytes := makeTinyPNG(t, 4, 4)
	if mime, kind, ext, ok := DetectMediaMIME(pngBytes); !ok || mime != "image/png" || kind != "image" || ext != ".png" {
		t.Fatalf("unexpected PNG sniff: %s %s %s ok=%v", mime, kind, ext, ok)
	}

	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	if mime, kind, ext, ok := DetectMediaMIME(jpegBytes); !ok || mime != "image/jpeg" || kind != "image" || ext != ".jpg" {
		t.Fatalf("unexpected JPEG sniff: %s %s %s ok=%v", mime, kind, ext, ok)
	}

	webpBytes := []byte{'R', 'I', 'F', 'F', 0x24, 0, 0, 0, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
	if mime, kind, ext, ok := DetectMediaMIME(webpBytes); !ok || mime != "image/webp" || kind != "image" || ext != ".webp" {
		t.Fatalf("unexpected WebP sniff: %s %s %s ok=%v", mime, kind, ext, ok)
	}

	if mime, kind, ext, ok := DetectMediaMIME(makeFakeMP4("isom")); !ok || mime != "video/mp4" || kind != "video" || ext != ".mp4" {
		t.Fatalf("unexpected MP4 sniff: %s %s %s ok=%v", mime, kind, ext, ok)
	}
	if mime, kind, ext, ok := DetectMediaMIME(makeFakeMP4("qt  ")); !ok || mime != "video/quicktime" || kind != "video" || ext != ".mov" {
		t.Fatalf("unexpected MOV sniff: %s %s %s ok=%v", mime, kind, ext, ok)
	}
	if _, _, _, ok := DetectMediaMIME([]byte("MZ\x90\x00not-a-media-file")); ok {
		t.Fatalf("expected non-media file to be rejected")
	}

	// Leading 'free' box before 'ftyp' (offset 8 -> 'free', then 'ftyp' + 'isom')
	prefixedMP4 := make([]byte, 40)
	prefixedMP4[3] = 8
	copy(prefixedMP4[4:8], "free")
	prefixedMP4[11] = 24
	copy(prefixedMP4[12:16], "ftyp")
	copy(prefixedMP4[16:20], "isom")
	if mime, kind, ext, ok := DetectMediaMIME(prefixedMP4); !ok || mime != "video/mp4" || kind != "video" || ext != ".mp4" {
		t.Fatalf("expected MP4 with leading free box to pass, got %s %s %s ok=%v", mime, kind, ext, ok)
	}

	// Direct 'wide'/'moov' QuickTime/MP4 atom without leading 'ftyp'
	moovMP4 := make([]byte, 24)
	moovMP4[3] = 24
	copy(moovMP4[4:8], "moov")
	if mime, kind, ext, ok := DetectMediaMIME(moovMP4); !ok || mime != "video/mp4" || kind != "video" || ext != ".mp4" {
		t.Fatalf("expected MP4 starting with moov atom to pass, got %s %s %s ok=%v", mime, kind, ext, ok)
	}

	if hint := SniffSignatureHint([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81}); hint != "matroska/webm" {
		t.Fatalf("expected matroska/webm hint, got %q", hint)
	}
}

func TestMediaUploadListAndThreePointDeleteLock(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping media integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	pool, err := db.OpenPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, `TRUNCATE TABLE invitations, sessions, users, workspaces RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(pool)
	su, _, err := authSvc.InitialSetup(ctx, auth.SetupInput{
		WorkspaceName: "MediaLab",
		Timezone:      "Asia/Jakarta",
		Locale:        "id",
		Name:          "Raka",
		Email:         "raka@medialab.id",
		Password:      "StrongPass123",
	})
	if err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewLocal(t.TempDir(), "http://localhost:8080", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(pool, store)

	// Upload library image, cover image, and library video
	imgBytes := makeTinyPNG(t, 12, 8)
	imgAsset, err := svc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "hero.png", "library", VideoClientMeta{}, bytes.NewReader(imgBytes))
	if err != nil {
		t.Fatalf("upload png failed: %v", err)
	}
	if imgAsset.Width == nil || *imgAsset.Width != 12 || *imgAsset.Height != 8 || imgAsset.PreviewURL == "" {
		t.Fatalf("unexpected image dimensions/url: %+v", imgAsset)
	}

	overrideAsset, err := svc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "alt.png", "library", VideoClientMeta{}, bytes.NewReader(imgBytes))
	if err != nil {
		t.Fatal(err)
	}

	coverAsset, err := svc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "cover.png", "cover", VideoClientMeta{}, bytes.NewReader(imgBytes))
	if err != nil {
		t.Fatalf("upload cover failed: %v", err)
	}

	wVid, hVid, durVid := 1080, 1920, 15000
	vidAsset, err := svc.UploadStream(ctx, su.Workspace.ID, su.User.ID, "reel.mp4", "library", VideoClientMeta{
		Width: &wVid, Height: &hVid, DurationMS: &durVid,
	}, bytes.NewReader(makeFakeMP4("isom")))
	if err != nil {
		t.Fatalf("upload mp4 failed: %v", err)
	}
	if vidAsset.DurationMS == nil || *vidAsset.DurationMS != 15000 {
		t.Fatalf("expected video duration 15000, got %+v", vidAsset)
	}

	// List purpose=library must hide coverAsset
	page, err := svc.List(ctx, su.Workspace.ID, "library", "", 20, "")
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("expected 3 library items, got %d err=%v", len(page.Items), err)
	}

	// Seed social account + scheduled post referencing imgAsset in post_media, overrideAsset in media_ids_override, coverAsset in cover_media_id
	var accID, postID string
	err = pool.QueryRow(ctx,
		`INSERT INTO social_accounts (workspace_id, platform, external_account_id, username, display_name, is_mock)
		 VALUES ($1, 'instagram', 'ig_1', '@medialab', 'MediaLab IG', TRUE) RETURNING id`,
		su.Workspace.ID,
	).Scan(&accID)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx,
		`INSERT INTO posts (workspace_id, author_id, title, status, scheduled_at)
		 VALUES ($1, $2, 'Locked Post', 'scheduled', NOW() + INTERVAL '1 hour') RETURNING id`,
		su.Workspace.ID, su.User.ID,
	).Scan(&postID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO post_media (post_id, media_id, position) VALUES ($1, $2, 0)`, postID, imgAsset.ID); err != nil {
		t.Fatal(err)
	}
	opts := `{"cover_mode":"custom","cover_media_id":"` + coverAsset.ID + `"}`
	ovr := `["` + overrideAsset.ID + `"]`
	if _, err := pool.Exec(ctx,
		`INSERT INTO post_targets (post_id, workspace_id, social_account_id, media_ids_override, platform_options, status)
		 VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, 'scheduled')`,
		postID, su.Workspace.ID, accID, ovr, opts,
	); err != nil {
		t.Fatal(err)
	}

	// All 3 references must return 409 MEDIA_IN_USE
	for _, blockedID := range []string{imgAsset.ID, overrideAsset.ID, coverAsset.ID} {
		err := svc.Delete(ctx, su.Workspace.ID, blockedID)
		var appErr *auth.AppError
		if !errors.As(err, &appErr) || appErr.Code != "MEDIA_IN_USE" {
			t.Fatalf("expected MEDIA_IN_USE for %s, got %v", blockedID, err)
		}
	}

	// Downgrade post to drafting -> delete succeeds (even with non-scheduled post_media reference!)
	if _, err := pool.Exec(ctx, `UPDATE posts SET status = 'drafting' WHERE id = $1`, postID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, su.Workspace.ID, imgAsset.ID); err != nil {
		t.Fatalf("expected Delete on drafting post media to succeed, got %v", err)
	}
	if err := svc.Delete(ctx, su.Workspace.ID, coverAsset.ID); err != nil {
		t.Fatalf("expected Delete cover on drafting post to succeed, got %v", err)
	}
}
