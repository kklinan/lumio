package locales

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
)

// LanguageOption describes a user-selectable display language.
type LanguageOption struct {
	Tag     string
	Autonym string
}

// SupportedLanguages lists all built-in display languages in menu display order.
var SupportedLanguages = []LanguageOption{
	{Tag: "zh-Hans", Autonym: "简体中文"},
	{Tag: "zh-Hant", Autonym: "繁體中文"},
	{Tag: "en", Autonym: "English"},
	{Tag: "ja", Autonym: "日本語"},
	{Tag: "ko", Autonym: "한국어"},
	{Tag: "es", Autonym: "Español"},
	{Tag: "fr", Autonym: "Français"},
	{Tag: "de", Autonym: "Deutsch"},
}

// Autonym returns the native display name for a language tag.
func Autonym(tag string) string {
	norm := i18n.Normalize(tag)
	if norm == "" {
		return ""
	}
	for _, opt := range SupportedLanguages {
		if opt.Tag == norm {
			return opt.Autonym
		}
	}
	if matched := i18n.Match([]string{norm}, Catalog.Languages()); matched != "" {
		for _, opt := range SupportedLanguages {
			if opt.Tag == matched {
				return opt.Autonym
			}
		}
	}
	if a := i18n.Autonym(norm); a != "" {
		return a
	}
	return norm
}

// MatchAcceptLanguage selects the best catalog language for an HTTP Accept-Language header,
// falling back to fallbackLocale when none matches.
func MatchAcceptLanguage(header, fallbackLocale string) string {
	type weighted struct {
		tag string
		q   float64
		idx int
	}
	var prefs []weighted
	for i, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" || part == "*" {
			continue
		}
		tagPart := part
		q := 1.0
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			tagPart = strings.TrimSpace(part[:semi])
			for _, param := range strings.Split(part[semi+1:], ";") {
				param = strings.TrimSpace(param)
				if after, ok := strings.CutPrefix(param, "q="); ok {
					if v, err := strconv.ParseFloat(strings.TrimSpace(after), 64); err == nil {
						q = v
					}
				}
			}
		}
		if q <= 0 {
			continue
		}
		if norm := i18n.Normalize(tagPart); norm != "" {
			prefs = append(prefs, weighted{tag: norm, q: q, idx: i})
		}
	}
	slices.SortStableFunc(prefs, func(a, b weighted) int {
		if a.q > b.q {
			return -1
		}
		if a.q < b.q {
			return 1
		}
		return a.idx - b.idx
	})
	tags := make([]string, len(prefs))
	for i, p := range prefs {
		tags[i] = p.tag
	}
	if matched := i18n.Match(tags, Catalog.Languages()); matched != "" {
		return matched
	}
	if fallbackLocale != "" {
		return fallbackLocale
	}
	if cur := i18n.Locale(); cur != "" {
		return cur
	}
	return Catalog.Source()
}
