package media

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"

	_ "golang.org/x/image/webp"
)

func DetectMediaMIME(head []byte) (mimeType, kind, ext string, ok bool) {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		brand := string(head[8:12])
		if brand == "qt  " {
			return "video/quicktime", "video", ".mov", true
		}
		if isMP4Brand(brand) || hasCompatibleMP4Brand(head) {
			return "video/mp4", "video", ".mp4", true
		}
	}

	detected := http.DetectContentType(head)
	switch detected {
	case "image/jpeg":
		return "image/jpeg", "image", ".jpg", true
	case "image/png":
		return "image/png", "image", ".png", true
	case "image/webp":
		return "image/webp", "image", ".webp", true
	}
	if len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		return "image/webp", "image", ".webp", true
	}
	return "", "", "", false
}

func isMP4Brand(brand string) bool {
	switch brand {
	case "isom", "iso2", "iso5", "iso6", "mp41", "mp42", "avc1", "M4V ", "f4v ", "MSNV":
		return true
	default:
		return false
	}
}

func hasCompatibleMP4Brand(head []byte) bool {
	if len(head) < 16 {
		return false
	}
	// Check compatible brands after minor version (offset 16..min(len,64)).
	limit := len(head)
	if limit > 64 {
		limit = 64
	}
	for i := 16; i+4 <= limit; i += 4 {
		if isMP4Brand(string(head[i : i+4])) {
			return true
		}
	}
	// If bytes 4..8 are ftyp with an unknown ISO BMFF brand other than qt, treat as mp4 container.
	return !bytes.Equal(head[8:12], []byte("qt  "))
}

func DecodeImageDimensions(r io.Reader) (int, int) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
