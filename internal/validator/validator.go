package validator

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	xMaxChars          = 280
	xTCoURLLength      = 23
	xMaxImages         = 4
	xMaxImageBytes     = 5 << 20
	xMaxVideoBytes     = 500 << 20
	igMaxChars         = 2200
	igMaxCarouselItems = 10
	igMaxImageBytes    = 8 << 20
	igMaxCarouselVid   = 100 << 20
	igMaxReelsBytes    = 300 << 20
	ttMaxChars         = 2200
	ttMaxVideoBytes    = 500 << 20
)

var urlPattern = regexp.MustCompile(`https?://[^\s]+`)

type ValidationIssue struct {
	TargetID        string         `json:"target_id"`
	SocialAccountID string         `json:"social_account_id"`
	Platform        string         `json:"platform"`
	Field           string         `json:"field"`
	Code            string         `json:"code"`
	Meta            map[string]any `json:"meta,omitempty"`
}

type MediaInput struct {
	ID         string
	MediaKind  string // "image" | "video"
	MimeType   string
	SizeBytes  int64
	DurationMS *int
	PreviewURL string
	StorageKey string
}

type InstagramOptions struct {
	ShareToFeed   bool              `json:"share_to_feed"`
	CoverMode     string            `json:"cover_mode"`
	ThumbOffsetMS int               `json:"thumb_offset_ms"`
	CoverMediaID  *string           `json:"cover_media_id"`
	AltTexts      map[string]string `json:"alt_texts,omitempty"`
}

type TikTokOptions struct {
	PublishMode           string `json:"publish_mode"`
	VideoCoverTimestampMS int    `json:"video_cover_timestamp_ms"`
	PrivacyLevel          string `json:"privacy_level"`
	AllowComment          bool   `json:"allow_comment"`
	AllowDuet             bool   `json:"allow_duet"`
	AllowStitch           bool   `json:"allow_stitch"`
}

type TargetInput struct {
	TargetID        string
	SocialAccountID string
	Platform        string
	Disconnected    bool
	HealthStatus    string
	Caption         string
	Media           []MediaInput
	PlatformOptions json.RawMessage
	CustomCover     *MediaInput
}

func addIssue(issues *[]ValidationIssue, in TargetInput, field, code string, meta map[string]any) {
	*issues = append(*issues, ValidationIssue{
		TargetID:        in.TargetID,
		SocialAccountID: in.SocialAccountID,
		Platform:        in.Platform,
		Field:           field,
		Code:            code,
		Meta:            meta,
	})
}

func weightedXLength(caption string) int {
	total := utf8.RuneCountInString(caption)
	for _, loc := range urlPattern.FindAllStringIndex(caption, -1) {
		rawRunes := utf8.RuneCountInString(caption[loc[0]:loc[1]])
		total = total - rawRunes + xTCoURLLength
	}
	return total
}

// ValidateTarget evaluates account state, caption length, media bounds, and platform options.
func ValidateTarget(publisherMode string, in TargetInput) []ValidationIssue {
	var issues []ValidationIssue

	if in.Disconnected {
		addIssue(&issues, in, "account", "VALIDATION_ACCOUNT_DISCONNECTED", nil)
		return issues
	}
	if publisherMode == "live" && in.HealthStatus == "reconnect_required" {
		addIssue(&issues, in, "account", "VALIDATION_ACCOUNT_RECONNECT_REQUIRED", nil)
	}

	switch in.Platform {
	case "x":
		validateX(&issues, in)
	case "instagram":
		validateInstagram(&issues, publisherMode, in)
	case "tiktok":
		validateTikTok(&issues, in)
	default:
		addIssue(&issues, in, "platform", "VALIDATION_INVALID_OPTION", map[string]any{"platform": in.Platform})
	}
	return issues
}

func validateX(issues *[]ValidationIssue, in TargetInput) {
	if actual := weightedXLength(in.Caption); actual > xMaxChars {
		addIssue(issues, in, "caption", "VALIDATION_CAPTION_TOO_LONG", map[string]any{"max": xMaxChars, "actual": actual})
	}
	if len(in.Media) == 0 {
		return
	}
	imgCount, vidCount := 0, 0
	for _, m := range in.Media {
		if m.MediaKind == "image" {
			imgCount++
			if m.SizeBytes > xMaxImageBytes {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TOO_LARGE", map[string]any{"max_bytes": xMaxImageBytes})
			}
			if m.MimeType != "image/jpeg" && m.MimeType != "image/png" && m.MimeType != "image/webp" {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TYPE_UNSUPPORTED", nil)
			}
		} else {
			vidCount++
			if m.MimeType != "video/mp4" {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TYPE_UNSUPPORTED", nil)
			}
			if m.SizeBytes > xMaxVideoBytes {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TOO_LARGE", map[string]any{"max_bytes": xMaxVideoBytes})
			}
		}
	}
	if imgCount > 0 && vidCount > 0 {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_MIX_UNSUPPORTED", nil)
	}
	if imgCount > xMaxImages || vidCount > 1 {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_COUNT_EXCEEDED", map[string]any{"max": xMaxImages})
	}
}

func validateInstagram(issues *[]ValidationIssue, publisherMode string, in TargetInput) {
	if actual := utf8.RuneCountInString(in.Caption); actual > igMaxChars {
		addIssue(issues, in, "caption", "VALIDATION_CAPTION_TOO_LONG", map[string]any{"max": igMaxChars, "actual": actual})
	}
	if len(in.Media) == 0 {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_REQUIRED", nil)
		return
	}
	if len(in.Media) > igMaxCarouselItems {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_COUNT_EXCEEDED", map[string]any{"max": igMaxCarouselItems})
	}

	isReels := len(in.Media) == 1 && in.Media[0].MediaKind == "video"
	isCarousel := len(in.Media) >= 2
	for _, m := range in.Media {
		if publisherMode == "live" && !strings.HasPrefix(strings.ToLower(m.PreviewURL), "https://") {
			addIssue(issues, in, "media", "VALIDATION_PUBLIC_HTTPS_REQUIRED", nil)
		}
		if m.MediaKind == "image" {
			if m.MimeType != "image/jpeg" && m.MimeType != "image/png" && m.MimeType != "image/webp" {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TYPE_UNSUPPORTED", nil)
			}
			if m.SizeBytes > igMaxImageBytes {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TOO_LARGE", map[string]any{"max_bytes": igMaxImageBytes})
			}
		} else {
			if m.MimeType != "video/mp4" && m.MimeType != "video/quicktime" {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TYPE_UNSUPPORTED", nil)
			}
			maxVid := int64(igMaxReelsBytes)
			if isCarousel {
				maxVid = igMaxCarouselVid
			}
			if m.SizeBytes > maxVid {
				addIssue(issues, in, "media", "VALIDATION_MEDIA_TOO_LARGE", map[string]any{"max_bytes": maxVid})
			}
		}
	}

	if len(in.PlatformOptions) > 0 && string(in.PlatformOptions) != "{}" {
		var opts InstagramOptions
		if err := json.Unmarshal(in.PlatformOptions, &opts); err != nil {
			addIssue(issues, in, "platform_options", "VALIDATION_INVALID_OPTION", nil)
			return
		}
		if isReels {
			switch opts.CoverMode {
			case "", "frame":
				if opts.ThumbOffsetMS < 0 {
					addIssue(issues, in, "thumb_offset_ms", "VALIDATION_INVALID_OPTION", nil)
				}
			case "custom":
				if opts.CoverMediaID == nil || *opts.CoverMediaID == "" || in.CustomCover == nil || in.CustomCover.MediaKind != "image" {
					addIssue(issues, in, "cover_media_id", "VALIDATION_INVALID_OPTION", nil)
				} else if publisherMode == "live" && !strings.HasPrefix(strings.ToLower(in.CustomCover.PreviewURL), "https://") {
					addIssue(issues, in, "cover_media_id", "VALIDATION_PUBLIC_HTTPS_REQUIRED", nil)
				}
			default:
				addIssue(issues, in, "cover_mode", "VALIDATION_INVALID_OPTION", nil)
			}
		}
	}
}

func validateTikTok(issues *[]ValidationIssue, in TargetInput) {
	if actual := utf8.RuneCountInString(in.Caption); actual > ttMaxChars {
		addIssue(issues, in, "caption", "VALIDATION_CAPTION_TOO_LONG", map[string]any{"max": ttMaxChars, "actual": actual})
	}
	if len(in.Media) == 0 {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_REQUIRED", nil)
		return
	}
	if len(in.Media) > 1 {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_COUNT_EXCEEDED", map[string]any{"max": 1})
		return
	}
	m := in.Media[0]
	if m.MediaKind != "video" || (m.MimeType != "video/mp4" && m.MimeType != "video/quicktime") {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_TYPE_UNSUPPORTED", nil)
	}
	if m.SizeBytes > ttMaxVideoBytes {
		addIssue(issues, in, "media", "VALIDATION_MEDIA_TOO_LARGE", map[string]any{"max_bytes": ttMaxVideoBytes})
	}

	opts := TikTokOptions{PublishMode: "inbox_draft", PrivacyLevel: "SELF_ONLY"}
	if len(in.PlatformOptions) > 0 && string(in.PlatformOptions) != "{}" {
		if err := json.Unmarshal(in.PlatformOptions, &opts); err != nil {
			addIssue(issues, in, "platform_options", "VALIDATION_INVALID_OPTION", nil)
			return
		}
		if opts.PublishMode == "" {
			opts.PublishMode = "inbox_draft"
		}
	}
	if opts.PublishMode != "inbox_draft" && opts.PublishMode != "direct_post" {
		addIssue(issues, in, "publish_mode", "VALIDATION_INVALID_OPTION", nil)
	}
	if opts.PublishMode == "direct_post" {
		switch opts.PrivacyLevel {
		case "PUBLIC_TO_EVERYONE", "MUTUAL_FOLLOW_FRIENDS", "SELF_ONLY":
		default:
			addIssue(issues, in, "privacy_level", "VALIDATION_INVALID_OPTION", nil)
		}
	}
	if opts.VideoCoverTimestampMS < 0 || (m.DurationMS != nil && *m.DurationMS > 0 && opts.VideoCoverTimestampMS > *m.DurationMS) {
		addIssue(issues, in, "video_cover_timestamp_ms", "VALIDATION_INVALID_OPTION", nil)
	}
}
