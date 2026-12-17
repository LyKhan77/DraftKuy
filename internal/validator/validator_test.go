package validator

import (
	"encoding/json"
	"strings"
	"testing"
)

func hasIssueCode(issues []ValidationIssue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

func TestValidateAccountState(t *testing.T) {
	issues := ValidateTarget("mock", TargetInput{
		TargetID:        "t1",
		SocialAccountID: "a1",
		Platform:        "x",
		Disconnected:    true,
		HealthStatus:    "active",
		Caption:         "ok",
	})
	if !hasIssueCode(issues, "VALIDATION_ACCOUNT_DISCONNECTED") {
		t.Fatalf("expected VALIDATION_ACCOUNT_DISCONNECTED, got %+v", issues)
	}

	issuesLive := ValidateTarget("live", TargetInput{
		TargetID:        "t1",
		SocialAccountID: "a1",
		Platform:        "x",
		HealthStatus:    "reconnect_required",
		Caption:         "ok",
	})
	if !hasIssueCode(issuesLive, "VALIDATION_ACCOUNT_RECONNECT_REQUIRED") {
		t.Fatalf("expected VALIDATION_ACCOUNT_RECONNECT_REQUIRED, got %+v", issuesLive)
	}
}

func TestValidateXRules(t *testing.T) {
	// URL weighted at 23 chars: 256 + 1 space + 50-char URL -> weighted 280 <= 280 (passes)
	longURL := "https://example.com/" + strings.Repeat("a", 40)
	base := strings.Repeat("x", 256) + " "
	okIssues := ValidateTarget("mock", TargetInput{
		Platform:     "x",
		HealthStatus: "active",
		Caption:      base + longURL,
	})
	if len(okIssues) != 0 {
		t.Fatalf("expected t.co weighted caption <=280 to pass, got %+v", okIssues)
	}

	// 281 chars fails
	badIssues := ValidateTarget("mock", TargetInput{
		Platform:     "x",
		HealthStatus: "active",
		Caption:      base + "y" + longURL,
	})
	if !hasIssueCode(badIssues, "VALIDATION_CAPTION_TOO_LONG") {
		t.Fatalf("expected VALIDATION_CAPTION_TOO_LONG, got %+v", badIssues)
	}

	// Mixed image + video rejected
	mixIssues := ValidateTarget("mock", TargetInput{
		Platform:     "x",
		HealthStatus: "active",
		Caption:      "mix",
		Media: []MediaInput{
			{ID: "m1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 1024},
			{ID: "m2", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 1024},
		},
	})
	if !hasIssueCode(mixIssues, "VALIDATION_MEDIA_MIX_UNSUPPORTED") {
		t.Fatalf("expected VALIDATION_MEDIA_MIX_UNSUPPORTED, got %+v", mixIssues)
	}

	// 5 images rejected, MOV video rejected, >5MB image rejected
	fiveImgs := make([]MediaInput, 5)
	for i := range fiveImgs {
		fiveImgs[i] = MediaInput{ID: "img", MediaKind: "image", MimeType: "image/png", SizeBytes: 100}
	}
	if !hasIssueCode(ValidateTarget("mock", TargetInput{Platform: "x", HealthStatus: "active", Media: fiveImgs}), "VALIDATION_MEDIA_COUNT_EXCEEDED") {
		t.Fatalf("expected 5 images to fail count")
	}
	if !hasIssueCode(ValidateTarget("mock", TargetInput{
		Platform: "x", HealthStatus: "active",
		Media: []MediaInput{{ID: "m1", MediaKind: "video", MimeType: "video/quicktime", SizeBytes: 1024}},
	}), "VALIDATION_MEDIA_TYPE_UNSUPPORTED") {
		t.Fatalf("expected MOV on X to fail")
	}
	if !hasIssueCode(ValidateTarget("mock", TargetInput{
		Platform: "x", HealthStatus: "active",
		Media: []MediaInput{{ID: "m1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 6 << 20}},
	}), "VALIDATION_MEDIA_TOO_LARGE") {
		t.Fatalf("expected >5MB image on X to fail")
	}
}

func TestValidateInstagramRules(t *testing.T) {
	if !hasIssueCode(ValidateTarget("mock", TargetInput{Platform: "instagram", HealthStatus: "active", Caption: "no media"}), "VALIDATION_MEDIA_REQUIRED") {
		t.Fatalf("expected IG without media to fail")
	}

	coverID := "cov-1"
	opts, _ := json.Marshal(InstagramOptions{CoverMode: "custom", CoverMediaID: &coverID, ShareToFeed: true})
	okReels := ValidateTarget("live", TargetInput{
		Platform:     "instagram",
		HealthStatus: "active",
		Caption:      "reel ok",
		Media: []MediaInput{
			{ID: "v1", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 50 << 20, PreviewURL: "https://cdn.example.com/v1.mp4"},
		},
		PlatformOptions: opts,
		CustomCover:     &MediaInput{ID: "cov-1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 100 << 10, PreviewURL: "https://cdn.example.com/c.jpg"},
	})
	if len(okReels) != 0 {
		t.Fatalf("expected valid live IG reels with HTTPS custom cover to pass, got %+v", okReels)
	}

	// Non-HTTPS in live mode fails
	httpIssues := ValidateTarget("live", TargetInput{
		Platform:     "instagram",
		HealthStatus: "active",
		Media:        []MediaInput{{ID: "i1", MediaKind: "image", MimeType: "image/jpeg", SizeBytes: 1000, PreviewURL: "http://localhost:8080/m.jpg"}},
	})
	if !hasIssueCode(httpIssues, "VALIDATION_PUBLIC_HTTPS_REQUIRED") {
		t.Fatalf("expected VALIDATION_PUBLIC_HTTPS_REQUIRED in live mode, got %+v", httpIssues)
	}

	// Missing custom cover asset fails
	badCover := ValidateTarget("mock", TargetInput{
		Platform:        "instagram",
		HealthStatus:    "active",
		Media:           []MediaInput{{ID: "v1", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 1000}},
		PlatformOptions: opts,
	})
	if !hasIssueCode(badCover, "VALIDATION_INVALID_OPTION") {
		t.Fatalf("expected missing custom cover to fail VALIDATION_INVALID_OPTION, got %+v", badCover)
	}
}

func TestValidateTikTokRules(t *testing.T) {
	if !hasIssueCode(ValidateTarget("mock", TargetInput{
		Platform:     "tiktok",
		HealthStatus: "active",
		Media:        []MediaInput{{ID: "i1", MediaKind: "image", MimeType: "image/png", SizeBytes: 1000}},
	}), "VALIDATION_MEDIA_TYPE_UNSUPPORTED") {
		t.Fatalf("expected image on TikTok to fail")
	}

	dur := 10000
	badOpts, _ := json.Marshal(TikTokOptions{
		PublishMode:           "direct_post",
		PrivacyLevel:          "INVALID_SCOPE",
		VideoCoverTimestampMS: 12000,
	})
	issues := ValidateTarget("mock", TargetInput{
		Platform:     "tiktok",
		HealthStatus: "active",
		Media: []MediaInput{
			{ID: "v1", MediaKind: "video", MimeType: "video/quicktime", SizeBytes: 20 << 20, DurationMS: &dur},
		},
		PlatformOptions: badOpts,
	})
	if !hasIssueCode(issues, "VALIDATION_INVALID_OPTION") {
		t.Fatalf("expected invalid privacy_level / cover timestamp to fail, got %+v", issues)
	}

	goodOpts, _ := json.Marshal(TikTokOptions{
		PublishMode:           "inbox_draft",
		PrivacyLevel:          "SELF_ONLY",
		VideoCoverTimestampMS: 3000,
	})
	ok := ValidateTarget("mock", TargetInput{
		Platform:     "tiktok",
		HealthStatus: "active",
		Media: []MediaInput{
			{ID: "v1", MediaKind: "video", MimeType: "video/mp4", SizeBytes: 20 << 20, DurationMS: &dur},
		},
		PlatformOptions: goodOpts,
	})
	if len(ok) != 0 {
		t.Fatalf("expected valid TikTok inbox_draft to pass, got %+v", ok)
	}
}
