package metadata

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MediaKind identifies whether a file is a photo or video.
type MediaKind string

const (
	MediaUnknown MediaKind = ""
	MediaPhoto   MediaKind = "photo"
	MediaVideo   MediaKind = "video"
)

var photoExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".heic": true,
	".heif": true,
	".avif": true,
	".png":  true,
	".webp": true,
	".gif":  true,
	".bmp":  true,
	".tif":  true,
	".tiff": true,
	".dng":  true,
	".cr2":  true,
	".cr3":  true,
	".nef":  true,
	".arw":  true,
	".raf":  true,
	".orf":  true,
	".rw2":  true,
}

var videoExtensions = map[string]bool{
	".mp4":  true,
	".mov":  true,
	".m4v":  true,
	".3gp":  true,
	".avi":  true,
	".mkv":  true,
	".mts":  true,
	".m2ts": true,
	".webm": true,
	".wmv":  true,
}

// ClassifyExtension returns MediaPhoto, MediaVideo, or MediaUnknown for a path or filename.
func ClassifyExtension(name string) MediaKind {
	ext := strings.ToLower(filepath.Ext(name))
	if photoExtensions[ext] {
		return MediaPhoto
	}
	if videoExtensions[ext] {
		return MediaVideo
	}
	return MediaUnknown
}

// Result describes the extracted timestamp and how it was determined.
type Result struct {
	CaptureTime time.Time
	Source      string
	Kind        MediaKind
}

var (
	// Matches YYYYMMDD_HHMMSS, YYYY-MM-DD HH.MM.SS, Screenshot_2026-11-26-09-41-01, etc.
	reDateTimeInName = regexp.MustCompile(`(?:^|[^\d])((?:19|20)\d{2})[-_.]?(0[1-9]|1[0-2])[-_.]?(0[1-9]|[12]\d|3[01])[-_.\sT]+([01]\d|2[0-3])[-_.:]?([0-5]\d)[-_.:]?([0-5]\d)(?:[^\d]|$)`)
	// Matches compact YYYYMMDDHHMMSS in filenames such as IMG20261126094101.jpg
	reCompactInName = regexp.MustCompile(`(?:^|[^\d])((?:19|20)\d{2})(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])([01]\d|2[0-3])([0-5]\d)([0-5]\d)(?:[^\d]|$)`)
	// Matches 13-digit Unix millisecond timestamps in WeChat / Android exports (e.g. mmexport1732585261000.jpg)
	reUnixMillis = regexp.MustCompile(`(?:^|[^\d])(1[4-9]\d{11}|2\d{12})(?:[^\d]|$)`)
)

// ExtractFromFile inspects a local media file's metadata, filename, and OS timestamps.
// fallbackModTime can be supplied (e.g. from phone ADB/MTP/Web upload lastModified) when > 0.
func ExtractFromFile(path string, origName string, fallbackTime time.Time) (Result, error) {
	if origName == "" {
		origName = filepath.Base(path)
	}
	kind := ClassifyExtension(origName)
	ext := strings.ToLower(filepath.Ext(origName))

	f, err := os.Open(path)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return Result{}, err
	}

	// 1. Container embedded metadata (EXIF / HEIC / QuickTime / MP4).
	switch ext {
	case ".jpg", ".jpeg":
		if t, src, ok := ExtractJPEGDate(f); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	case ".heic", ".heif", ".avif", ".cr3":
		if t, src, ok := ExtractHEIFDate(f, info.Size()); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	case ".png":
		if t, src, ok := ExtractPNGDate(f); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	case ".webp":
		if t, src, ok := ExtractWebPDate(f); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	case ".tif", ".tiff", ".dng", ".cr2", ".nef", ".arw", ".orf", ".rw2":
		if t, src, ok := ExtractTIFFStreamDate(f); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	case ".mp4", ".mov", ".m4v", ".3gp":
		if t, src, ok := ExtractVideoDate(f, info.Size()); ok {
			return Result{CaptureTime: t, Source: src, Kind: kind}, nil
		}
	}

	// 2. Filename pattern fallback (e.g., Android/Screenshot/WeChat exported media without EXIF).
	if t, ok := ParseFilenameDate(origName); ok {
		return Result{CaptureTime: t, Source: "文件名时间", Kind: kind}, nil
	}

	// 3. Explicit device/browser timestamp if provided (for temporary pulled/uploaded files whose local BirthTime is "now").
	if !fallbackTime.IsZero() && isValidYear(fallbackTime.Year()) {
		return Result{CaptureTime: fallbackTime.In(time.Local), Source: "设备文件时间", Kind: kind}, nil
	}

	// 4. OS file creation time (BirthTime on macOS/Windows) vs ModTime (take the earlier valid timestamp, as copying often resets BirthTime while preserving ModTime or vice versa).
	modT := info.ModTime().In(time.Local)
	if birthT, ok := fileBirthTime(path, info); ok {
		if !isValidYear(modT.Year()) || birthT.Before(modT) {
			return Result{CaptureTime: birthT, Source: "文件创建时间", Kind: kind}, nil
		}
	}
	return Result{CaptureTime: modT, Source: "文件修改时间", Kind: kind}, nil
}

// ParseFilenameDate extracts a timestamp encoded in common mobile photo/video filenames.
func ParseFilenameDate(filename string) (time.Time, bool) {
	stem := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))

	for _, re := range []*regexp.Regexp{reDateTimeInName, reCompactInName} {
		if m := re.FindStringSubmatch(stem); len(m) == 7 {
			yr, _ := strconv.Atoi(m[1])
			mo, _ := strconv.Atoi(m[2])
			dy, _ := strconv.Atoi(m[3])
			hr, _ := strconv.Atoi(m[4])
			mn, _ := strconv.Atoi(m[5])
			sc, _ := strconv.Atoi(m[6])
			t := time.Date(yr, time.Month(mo), dy, hr, mn, sc, 0, time.Local)
			if isValidYear(t.Year()) && t.Month() == time.Month(mo) && t.Day() == dy {
				return t, true
			}
		}
	}

	if m := reUnixMillis.FindStringSubmatch(stem); len(m) == 2 {
		ms, err := strconv.ParseInt(m[1], 10, 64)
		if err == nil {
			t := time.UnixMilli(ms).In(time.Local)
			if isValidYear(t.Year()) {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
