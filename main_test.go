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
	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()

	sampleFile := filepath.Join(tmpSrc, "IMG_20261126_094101.jpg")
	if err := os.WriteFile(sampleFile, []byte("photo-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp()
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
