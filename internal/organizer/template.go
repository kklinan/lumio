package organizer

import (
	"errors"
	"path"
	"path/filepath"
	"strings"
	"time"

	"lumio/internal/metadata"
)

const (
	DefaultDirTemplate  = "{YYYY}/{MM}"
	DefaultNameTemplate = "{YYYY}{MM}{DD}{HH}{mm}{ss}{seq}"
)

// TemplateVariables lists all supported placeholder tokens for custom directory & filename templates.
var TemplateVariables = []string{
	"{YYYY}", "{MM}", "{DD}", "{HH}", "{mm}", "{ss}", "{seq}", "{orig}", "{camera}", "{kind}",
}

// ValidateTemplates checks custom directory and filename templates for safety and completeness.
func ValidateTemplates(dirTmpl, nameTmpl string) error {
	nameTmpl = strings.TrimSpace(nameTmpl)
	if nameTmpl == "" {
		return errors.New("filename template cannot be empty")
	}
	if strings.ContainsAny(nameTmpl, `/\`) {
		return errors.New("filename template cannot contain path separators")
	}
	dirTmpl = strings.TrimSpace(dirTmpl)
	for _, seg := range strings.FieldsFunc(dirTmpl, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return errors.New("directory template cannot contain '..'")
		}
	}
	return nil
}

// FormatSamplePath returns an example relative destination path (e.g. "2026/11/20261126094101001.jpg")
// for the current naming configuration.
func FormatSamplePath(cfg Config, t time.Time, seq int) string {
	sample := SourceItem{
		OrigName:    "IMG_4821.jpg",
		OrigExt:     ".jpg",
		Kind:        metadata.MediaPhoto,
		CaptureTime: t,
		CameraLabel: "iPhone_16_Pro",
	}
	relDir := renderRelativeDir(cfg, t, sample)
	stem := renderCustomStem(cfg, t, sample, seq)
	if relDir == "" {
		return stem + ".jpg"
	}
	return path.Join(relDir, stem+".jpg")
}

func renderRelativeDir(cfg Config, t time.Time, src SourceItem) string {
	if cfg.Format != FormatCustom {
		return t.Format("2006") + "/" + t.Format("01")
	}
	tmpl := strings.TrimSpace(cfg.DirTemplate)
	if tmpl == "" {
		tmpl = DefaultDirTemplate
	}
	expanded := expandTemplateTokens(tmpl, t, src, "")
	rawSegs := strings.FieldsFunc(expanded, func(r rune) bool { return r == '/' || r == '\\' })
	var cleanSegs []string
	for _, seg := range rawSegs {
		s := sanitizePathComponent(seg)
		if s == "" || s == "." || s == ".." {
			continue
		}
		cleanSegs = append(cleanSegs, s)
	}
	if len(cleanSegs) == 0 {
		return t.Format("2006") + "/" + t.Format("01")
	}
	return strings.Join(cleanSegs, "/")
}

func renderCustomStem(cfg Config, t time.Time, src SourceItem, seq int) string {
	if cfg.Format != FormatCustom {
		return formatPrefix(cfg.Format, t) + formatSeq(seq)
	}
	tmpl := strings.TrimSpace(cfg.NameTemplate)
	if tmpl == "" {
		tmpl = DefaultNameTemplate
	}
	hasSeq := strings.Contains(tmpl, "{seq}")
	expanded := expandTemplateTokens(tmpl, t, src, formatSeq(seq))
	stem := sanitizePathComponent(expanded)
	if stem == "" {
		stem = formatPrefix(FormatDateTimeSeq, t) + formatSeq(seq)
	} else if !hasSeq && seq > 1 {
		stem = stem + "_" + formatSeq(seq)
	}
	return stem
}

func renderStemCounterKey(cfg Config, t time.Time, src SourceItem) string {
	if cfg.Format != FormatCustom {
		return formatPrefix(cfg.Format, t)
	}
	tmpl := strings.TrimSpace(cfg.NameTemplate)
	if tmpl == "" {
		tmpl = DefaultNameTemplate
	}
	return expandTemplateTokens(tmpl, t, src, "#SEQ#")
}

func expandTemplateTokens(tmpl string, t time.Time, src SourceItem, seqStr string) string {
	origStem := strings.TrimSuffix(filepath.Base(src.OrigName), filepath.Ext(src.OrigName))
	origStem = sanitizePathComponent(origStem)
	if origStem == "" {
		origStem = "media"
	}
	cam := sanitizePathComponent(src.CameraLabel)
	if cam == "" {
		cam = metadata.FormatCameraName(src.CameraMake, src.CameraModel)
	}
	if cam == "" {
		cam = "Unknown"
	}
	kindStr := "photo"
	if src.Kind == metadata.MediaVideo {
		kindStr = "video"
	}

	repl := strings.NewReplacer(
		"{YYYY}", t.Format("2006"),
		"{MM}", t.Format("01"),
		"{DD}", t.Format("02"),
		"{HH}", t.Format("15"),
		"{mm}", t.Format("04"),
		"{ss}", t.Format("05"),
		"{seq}", seqStr,
		"{orig}", origStem,
		"{camera}", cam,
		"{kind}", kindStr,
	)
	return repl.Replace(tmpl)
}

func sanitizePathComponent(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	repl := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_", "\x00", "",
	)
	s = repl.Replace(s)
	s = strings.Trim(s, " .")
	if s == "." || s == ".." {
		return ""
	}
	return s
}

var macOSBundleExts = map[string]bool{
	".app":               true,
	".photoslibrary":     true,
	".photoboothlibrary": true,
	".bundle":            true,
	".framework":         true,
	".rtfd":              true,
	".pages":             true,
	".key":               true,
	".numbers":           true,
	".xcodeproj":         true,
	".xcworkspace":       true,
	".kext":              true,
	".plugin":            true,
}

func isMacOSBundleDir(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext != "" && macOSBundleExts[ext]
}

// IsLikelyScreenshot reports whether a filename matches common OS/app screenshot naming conventions.
func IsLikelyScreenshot(origName string) bool {
	return metadata.IsScreenshotName(origName)
}

// IsLikelyScreenshotItem reports whether item is a screenshot based on extracted OS/EXIF metadata,
// parent directory (e.g. Screenshots / 截屏), iOS PNG naming, or filename conventions.
func IsLikelyScreenshotItem(item SourceItem) bool {
	if item.IsScreenshot {
		return true
	}
	if metadata.IsScreenshotName(item.OrigName) {
		return true
	}
	if metadata.HasScreenshotDirSegment(item.SourceGroup) ||
		metadata.HasScreenshotDirSegment(item.DisplaySource) ||
		metadata.HasScreenshotDirSegment(filepath.Dir(item.LocalPath)) {
		return true
	}
	return false
}

// FilterDateStatus describes validation results for FilterConfig.DateFrom and FilterConfig.DateTo.
type FilterDateStatus int

const (
	FilterDateOK FilterDateStatus = iota
	FilterDateInvalidFrom
	FilterDateInvalidTo
	FilterDateRangeReversed
)

// ParseFilterDate strictly parses a YYYY-MM-DD calendar date in local time (1970..2100).
// Returns (zero, true) if s is empty; returns (zero, false) if s is malformed or non-existent (e.g. 2026-02-30).
func ParseFilterDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, true
	}
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	if t.Format("2006-01-02") != s || t.Year() < 1970 || t.Year() > 2100 {
		return time.Time{}, false
	}
	return t, true
}

// ValidateFilterDates validates both date bounds and ensures DateFrom <= DateTo when both are set.
func ValidateFilterDates(f FilterConfig) FilterDateStatus {
	fromT, fromOK := ParseFilterDate(f.DateFrom)
	if !fromOK {
		return FilterDateInvalidFrom
	}
	toT, toOK := ParseFilterDate(f.DateTo)
	if !toOK {
		return FilterDateInvalidTo
	}
	if !fromT.IsZero() && !toT.IsZero() && fromT.After(toT) {
		return FilterDateRangeReversed
	}
	return FilterDateOK
}

// MatchesFilter reports whether item passes all active filter criteria.
func MatchesFilter(item SourceItem, f FilterConfig) bool {
	ext := strings.ToLower(item.OrigExt)
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(item.OrigName))
	}
	if f.ExcludeTIFF && (ext == ".tif" || ext == ".tiff") {
		return false
	}
	if f.ExcludeGIF && ext == ".gif" {
		return false
	}
	if f.SkipScreenshots && IsLikelyScreenshotItem(item) {
		return false
	}
	if f.MinSizeKB > 0 && item.Kind != metadata.MediaSidecar && item.Size < f.MinSizeKB*1024 {
		return false
	}
	if fromT, ok := ParseFilterDate(f.DateFrom); ok && !fromT.IsZero() {
		if item.CaptureTime.In(time.Local).Before(fromT) {
			return false
		}
	}
	if toT, ok := ParseFilterDate(f.DateTo); ok && !toT.IsZero() {
		endOfDay := toT.Add(24 * time.Hour)
		if !item.CaptureTime.In(time.Local).Before(endOfDay) {
			return false
		}
	}
	return true
}

// FilterItems returns the subset of items matching f while preserving order.
func FilterItems(items []SourceItem, f FilterConfig) []SourceItem {
	if !f.ExcludeTIFF && !f.ExcludeGIF && !f.SkipScreenshots && f.MinSizeKB <= 0 &&
		strings.TrimSpace(f.DateFrom) == "" && strings.TrimSpace(f.DateTo) == "" {
		return items
	}
	out := make([]SourceItem, 0, len(items))
	for _, it := range items {
		if MatchesFilter(it, f) {
			out = append(out, it)
		}
	}
	return out
}
