package media

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"

	_ "golang.org/x/image/webp"
)

func DetectMediaMIME(head []byte) (mimeType, kind, ext string, ok bool) {
	if mimeType, kind, ext, ok := detectISOBMFF(head); ok {
		return mimeType, kind, ext, true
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

func detectISOBMFF(head []byte) (mimeType, kind, ext string, ok bool) {
	hasLeadingVideoAtom := false
	for offset, step := 0, 0; offset+8 <= len(head) && step < 16; step++ {
		rawSize := binary.BigEndian.Uint32(head[offset : offset+4])
		boxType := string(head[offset+4 : offset+8])
		boxSize := uint64(rawSize)
		if rawSize == 1 {
			if offset+16 > len(head) {
				break
			}
			boxSize = binary.BigEndian.Uint64(head[offset+8 : offset+16])
			if boxSize < 16 {
				break
			}
		} else if rawSize != 0 && rawSize < 8 {
			break
		}

		if boxType == "ftyp" && offset+12 <= len(head) {
			brand := string(head[offset+8 : offset+12])
			if brand == "qt  " {
				return "video/quicktime", "video", ".mov", true
			}
			if isMP4Brand(brand) || hasCompatibleMP4Brand(head[offset:]) {
				return "video/mp4", "video", ".mp4", true
			}
			return "", "", "", false
		}

		if offset == 0 && isTopLevelVideoAtom(boxType) {
			hasLeadingVideoAtom = true
		}

		if !isSkipOrVideoLeadBox(boxType) || boxSize == 0 || boxSize > uint64(len(head)-offset) {
			break
		}
		offset += int(boxSize)
	}
	if hasLeadingVideoAtom {
		return "video/mp4", "video", ".mp4", true
	}
	return "", "", "", false
}

func isTopLevelVideoAtom(boxType string) bool {
	switch boxType {
	case "moov", "mdat", "wide", "free", "skip", "pnot":
		return true
	default:
		return false
	}
}

func isSkipOrVideoLeadBox(boxType string) bool {
	switch boxType {
	case "free", "skip", "wide", "uuid":
		return true
	default:
		return false
	}
}

func isMP4Brand(brand string) bool {
	switch brand {
	case "isom", "iso2", "iso5", "iso6", "mp41", "mp42", "avc1", "M4V ", "f4v ", "MSNV":
		return true
	default:
		return false
	}
}

func hasCompatibleMP4Brand(ftypBox []byte) bool {
	if len(ftypBox) < 16 {
		return false
	}
	limit := len(ftypBox)
	if limit > 64 {
		limit = 64
	}
	for i := 16; i+4 <= limit; i += 4 {
		if isMP4Brand(string(ftypBox[i : i+4])) {
			return true
		}
	}
	// If bytes 4..8 are ftyp with an unknown ISO BMFF brand other than qt, treat as mp4 container.
	return !bytes.Equal(ftypBox[8:12], []byte("qt  "))
}

// SniffSignatureHint classifies common rejected container signatures for upload diagnostics.
func SniffSignatureHint(head []byte) string {
	switch {
	case len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "matroska/webm"
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI ":
		return "avi"
	case len(head) >= 1 && head[0] == 0x47 && (len(head) < 189 || head[188] == 0x47):
		return "mpeg-ts"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "ftyp:" + string(head[8:12])
	case bytes.HasPrefix(bytes.TrimSpace(head), []byte("<")):
		return "html/text"
	default:
		n := len(head)
		if n > 12 {
			n = 12
		}
		return "hex:" + hex.EncodeToString(head[:n])
	}
}

func DecodeImageDimensions(r io.Reader) (int, int) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
