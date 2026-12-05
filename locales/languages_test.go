package locales

import (
	"testing"
)

func TestAllSupportedLanguagesComplete(t *testing.T) {
	langs := Catalog.Languages()
	if len(langs) < 8 {
		t.Fatalf("expected at least 8 catalog languages, got %v", langs)
	}

	for _, opt := range SupportedLanguages {
		m := In(opt.Tag)
		if got := m.TopTitle(); got == "" || got == "topTitle" {
			t.Errorf("locale %s missing topTitle: %q", opt.Tag, got)
		}
		if got := m.AppWindowTitle(); got == "" || got == "appWindowTitle" {
			t.Errorf("locale %s missing appWindowTitle: %q", opt.Tag, got)
		}
		if got := m.CtaStartCount(3); got == "" || got == "ctaStartCount" {
			t.Errorf("locale %s missing ctaStartCount: %q", opt.Tag, got)
		}
		if got := m.MobileHeading(); got == "" || got == "mobileHeading" {
			t.Errorf("locale %s missing mobileHeading: %q", opt.Tag, got)
		}
	}
}

func TestAutonymAndAcceptLanguageMatching(t *testing.T) {
	if got := Autonym("zh-CN"); got != "简体中文" {
		t.Fatalf("Autonym(zh-CN) = %q, want 简体中文", got)
	}
	if got := Autonym("zh-TW"); got != "繁體中文" {
		t.Fatalf("Autonym(zh-TW) = %q, want 繁體中文", got)
	}
	if got := Autonym("ko-KR"); got != "한국어" {
		t.Fatalf("Autonym(ko-KR) = %q, want 한국어", got)
	}
	if got := Autonym("es-MX"); got != "Español" {
		t.Fatalf("Autonym(es-MX) = %q, want Español", got)
	}

	cases := []struct {
		header   string
		fallback string
		want     string
	}{
		{"zh-CN,zh;q=0.9,en;q=0.8", "en", "zh-Hans"},
		{"zh-TW,zh-Hant;q=0.9", "en", "zh-Hant"},
		{"ja-JP,ja;q=0.9,en-US;q=0.8", "en", "ja"},
		{"ko-KR,ko;q=0.9", "en", "ko"},
		{"es-ES,es;q=0.9,en;q=0.8", "en", "es"},
		{"fr-FR,fr;q=0.9", "en", "fr"},
		{"de-DE,de;q=0.9", "en", "de"},
		{"en-US,en;q=0.9", "zh-Hans", "en"},
		{"it-IT,pt-BR;q=0.8", "ja", "ja"},
		{"", "ko", "ko"},
	}
	for _, tc := range cases {
		if got := MatchAcceptLanguage(tc.header, tc.fallback); got != tc.want {
			t.Errorf("MatchAcceptLanguage(%q, %q) = %q, want %q", tc.header, tc.fallback, got, tc.want)
		}
	}
}
