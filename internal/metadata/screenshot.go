package metadata

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reIOSPNGScreenshot = regexp.MustCompile(`(?i)^img_e?\d+\.png$`)
	screenshotNameKeys = []string{
		"screenshot", "screen shot", "screen_shot", "screen-shot",
		"screencap", "screenclip", "screencapture",
		"screenrecording", "screen recording", "screen_recording",
		"cleanshot", "snipaste", "pixpin", "shottr", "xnip", "rpreplay_", "snip_",
		"截屏", "截图", "螢幕截圖", "屏幕截图", "录屏", "螢幕錄影",
		"スクリーンショット", "스크린샷", "captura", "bildschirmfoto",
	}
	screenshotDirNames = map[string]bool{
		"screenshots":       true,
		"screenshot":        true,
		"screencaps":        true,
		"screen recordings": true,
		"截屏":                true,
		"截图":                true,
		"屏幕截图":              true,
		"螢幕截圖":              true,
	}
	screenshotHeaderMarkers = [][]byte{
		[]byte("screenshot"),
		[]byte("screen shot"),
		[]byte("screen capture"),
		[]byte("screencapture"),
		[]byte("kmditemisscreencapture"),
		[]byte("cleanshot"),
		[]byte("snipaste"),
		[]byte("pixpin"),
		[]byte("shottr"),
		[]byte("xnip"),
	}
)

// IsScreenshotName reports whether a filename or path strongly indicates an OS/app screenshot or screen recording.
func IsScreenshotName(nameOrPath string) bool {
	base := strings.ToLower(strings.TrimSpace(filepath.Base(nameOrPath)))
	for _, kw := range screenshotNameKeys {
		if strings.Contains(base, kw) {
			return true
		}
	}
	if reIOSPNGScreenshot.MatchString(base) {
		return true
	}
	return HasScreenshotDirSegment(filepath.Dir(nameOrPath))
}

// HasScreenshotDirSegment reports whether any directory segment in p is a known screenshots folder.
func HasScreenshotDirSegment(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	for _, seg := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if screenshotDirNames[strings.ToLower(strings.TrimSpace(seg))] {
			return true
		}
	}
	return false
}

// detectScreenshot inspects OS extended attributes, filename/path patterns, iOS PNG conventions,
// and embedded EXIF/PNG/XMP header markers to reliably detect screenshots across macOS, iOS, Android, and Windows.
func detectScreenshot(f *os.File, path, origName, ext, camMake, camModel string) bool {
	if IsScreenshotName(origName) || HasScreenshotDirSegment(filepath.Dir(path)) {
		return true
	}
	if hasOSScreenshotAttr(path) {
		return true
	}
	// iOS / macOS PNG files without camera Make/Model are very often screenshots,
	// and iOS explicitly embeds "Screenshot" in PNG/JPEG EXIF UserComment (0x9286) or Software (0x0131).
	if f != nil && (ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".heic") {
		if hasEmbeddedScreenshotMarker(f) {
			return true
		}
	}
	// Additional guard: PNG with no camera Make/Model and filename starting with "img_" is an Apple screenshot.
	if ext == ".png" && camMake == "" && camModel == "" && strings.HasPrefix(strings.ToLower(origName), "img_") {
		return true
	}
	return false
}

func hasEmbeddedScreenshotMarker(f *os.File) bool {
	// Read up to 64 KB from start of file (covers JPEG APP1/XMP, PNG eXIf/tEXt/iTXt, WebP headers).
	buf := make([]byte, 64*1024)
	n, err := f.ReadAt(buf, 0)
	if (err != nil && err != io.EOF) || n == 0 {
		return false
	}
	lower := bytes.ToLower(buf[:n])
	for _, marker := range screenshotHeaderMarkers {
		if bytes.Contains(lower, marker) {
			return true
		}
	}
	return false
}
