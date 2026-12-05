package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
)

func TestLumioNativeUIView(t *testing.T) {
	prevSettings := settingsPathOverride
	settingsPathOverride = filepath.Join(t.TempDir(), "lumio-settings.json")
	t.Cleanup(func() { settingsPathOverride = prevSettings })

	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()

	sampleFile := filepath.Join(tmpSrc, "IMG_20261126_094101.jpg")
	if err := os.WriteFile(sampleFile, []byte("photo-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp()
	a.language = ""
	a.cfg.TargetDir = tmpDst
	a.cfg.Format = organizer.FormatDateTimeSeq
	a.formatIdx = 0

	a.sourceItems = []organizer.SourceItem{
		{
			ID:            sampleFile,
			OrigName:      "IMG_20261126_094101.jpg",
			OrigExt:       ".jpg",
			SourceGroup:   tmpSrc,
			LocalPath:     sampleFile,
			DisplaySource: sampleFile,
			Size:          10,
			Kind:          metadata.MediaPhoto,
			CaptureTime:   time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local),
			TimeSource:    "EXIF",
		},
	}
	a.rebuildPlanSync()

	tt := ui.NewTester(a.view, 1140, 750)
	tt.SetLocale("zh-Hans")
	if !tt.HasText("Lumio 相册整理") {
		t.Fatalf("missing header title in texts: %v", tt.Texts())
	}
	if !tt.HasText("2026/11/20261126094101001.jpg") {
		t.Fatalf("expected datetime_seq preview in table, texts: %v", tt.Texts())
	}

	// Switch naming format to 年月日 + 序号 and verify live plan update
	if err := tt.Click("年月日 + 序号"); err != nil {
		t.Fatal(err)
	}
	// Wait/sync plan for tester
	a.rebuildPlanSync()
	tt.Frame()
	if !tt.HasText("2026/11/20261126001.jpg") {
		t.Fatalf("expected date_seq preview 2026/11/20261126001.jpg after format switch, texts: %v", tt.Texts())
	}

	// Switch to LAN QR Code tab and verify QR server starts cleanly
	if err := tt.Click("扫码快传"); err != nil {
		t.Fatal(err)
	}
	defer a.stopLANServer()
	if !tt.HasText("使用 iPhone 相机或安卓浏览器扫码上传") {
		t.Fatalf("expected LAN QR panel to render, texts: %v", tt.Texts())
	}
}

func TestLumioMultiLanguageUI(t *testing.T) {
	prevSettings := settingsPathOverride
	settingsPathOverride = filepath.Join(t.TempDir(), "lumio-settings.json")
	t.Cleanup(func() { settingsPathOverride = prevSettings })

	a := newApp()
	a.language = ""
	a.cfg.TargetDir = t.TempDir()

	tt := ui.NewTester(a.view, 1140, 750)

	cases := []struct {
		locale    string
		wantTitle string
		wantTab   string
	}{
		{"en", "Lumio Photo Organizer", "QR Transfer"},
		{"zh-Hans", "Lumio 相册整理", "扫码快传"},
		{"zh-Hant", "Lumio 相簿整理", "掃碼快傳"},
		{"ja", "Lumio 写真整理", "QR 転送"},
		{"ko", "Lumio 사진 정리", "QR 전송"},
		{"es", "Lumio Organizador", "Código QR"},
		{"fr", "Lumio Organiseur", "Code QR"},
		{"de", "Lumio Foto-Organizer", "QR-Transfer"},
	}

	for _, tc := range cases {
		tt.SetLocale(tc.locale)
		if !tt.HasText(tc.wantTitle) {
			t.Errorf("locale %s: missing title %q in texts: %v", tc.locale, tc.wantTitle, tt.Texts())
		}
		if !tt.HasText(tc.wantTab) {
			t.Errorf("locale %s: missing tab %q in texts: %v", tc.locale, tc.wantTab, tt.Texts())
		}
	}

	// Verify explicit language switching via app state overrides system locale immediately
	tt.SetLocale("en")
	a.setLanguage("ko")
	tt.Frame()
	if !tt.HasText("Lumio 사진 정리") || !tt.HasText("한국어") {
		t.Fatalf("expected Korean UI after setLanguage(ko), texts: %v", tt.Texts())
	}

	a.setLanguage("es")
	tt.Frame()
	if !tt.HasText("Lumio Organizador") || !tt.HasText("Español") {
		t.Fatalf("expected Spanish UI after setLanguage(es), texts: %v", tt.Texts())
	}

	// Reset to system locale and verify persistence
	a.setLanguage("ja")
	if loaded := loadSettings(); loaded.Language != "ja" {
		t.Fatalf("expected persisted language ja, got %q", loaded.Language)
	}
	a.setLanguage("")
	tt.Frame()
	if !tt.HasText("Lumio Photo Organizer") || !tt.HasText("System") {
		t.Fatalf("expected English UI after resetting to system locale, texts: %v", tt.Texts())
	}
}
