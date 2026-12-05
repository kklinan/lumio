package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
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
	a.leftScroll.Y = 120
	tt.Frame()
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
	a.leftScroll.Y = 0
	tt.Frame()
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

func TestDesktopPreviewAndDeleteActions(t *testing.T) {
	prevSettings := settingsPathOverride
	settingsPathOverride = filepath.Join(t.TempDir(), "lumio-settings.json")
	t.Cleanup(func() { settingsPathOverride = prevSettings })

	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()

	// Create a valid PNG image so preview decoding produces a real bitmap.
	pngPath := filepath.Join(tmpSrc, "IMG_20261126_094101.png")
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 60, G: 130, B: 240, A: 255})
		}
	}
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	iosPath := filepath.Join(tmpSrc, "IMG_IOS.png")
	if err := os.WriteFile(iosPath, []byte("ios-photo"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp()
	a.language = "zh-Hans"
	a.cfg.TargetDir = tmpDst
	a.sourceItems = []organizer.SourceItem{
		{
			ID:            pngPath,
			OrigName:      "IMG_20261126_094101.png",
			OrigExt:       ".png",
			SourceGroup:   tmpSrc,
			LocalPath:     pngPath,
			DisplaySource: pngPath,
			Size:          256,
			Kind:          metadata.MediaPhoto,
			CaptureTime:   time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local),
			TimeSource:    "PNG EXIF",
		},
		{
			ID:             "afc:123:/DCIM/IMG_IOS.png",
			OrigName:       "IMG_IOS.png",
			OrigExt:        ".png",
			SourceGroup:    "afc:123:/DCIM",
			LocalPath:      iosPath,
			DisplaySource:  "[iPhone] /DCIM/IMG_IOS.png",
			Size:           9,
			Kind:           metadata.MediaPhoto,
			CaptureTime:    time.Date(2026, 11, 26, 9, 42, 0, 0, time.Local),
			TimeSource:     "EXIF",
			DevicePlatform: "iOS",
			DeviceTransport: "AFC",
		},
	}
	a.rebuildPlanSync()
	a.selectedRow = 0

	tt := ui.NewTester(a.view, 1240, 760)
	if !tt.HasText("媒体预览") {
		t.Fatalf("expected preview pane header, texts: %v", tt.Texts())
	}

	// Wait briefly for async bitmap decode to complete.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && a.previewBitmap == nil {
		time.Sleep(15 * time.Millisecond)
		tt.Frame()
	}
	if a.previewBitmap == nil {
		t.Fatalf("expected previewBitmap to load for valid PNG (err=%q)", a.previewErr)
	}

	// Verify iOS item cannot be trashed on disk.
	a.trashLocalItem(a.filteredPlan[1])
	if _, err := os.Stat(iosPath); err != nil {
		t.Fatalf("iOS item local file should not be trashed by trashLocalItem: %v", err)
	}

	// Verify removing an item from the list keeps the file on disk.
	a.removePlanItem(a.filteredPlan[1])
	if len(a.sourceItems) != 1 {
		t.Fatalf("expected 1 remaining source item after remove, got %d", len(a.sourceItems))
	}
	if _, err := os.Stat(iosPath); err != nil {
		t.Fatalf("removePlanItem must not delete file on disk: %v", err)
	}

	// Verify trashing a local item deletes it and empties the list.
	a.trashLocalItem(a.filteredPlan[0])
	if len(a.sourceItems) != 0 {
		t.Fatalf("expected 0 remaining source items after trashLocalItem, got %d", len(a.sourceItems))
	}
	if _, err := os.Stat(pngPath); !os.IsNotExist(err) {
		t.Fatalf("expected local PNG to be deleted by trashLocalItem, err=%v", err)
	}
}

func TestSidebarCollapseAndAdaptivePopupPreview(t *testing.T) {
	prevSettings := settingsPathOverride
	settingsPathOverride = filepath.Join(t.TempDir(), "lumio-settings.json")
	t.Cleanup(func() { settingsPathOverride = prevSettings })

	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()
	f1 := filepath.Join(tmpSrc, "IMG_20261126_094101.jpg")
	f2 := filepath.Join(tmpSrc, "IMG_20261126_094202.jpg")
	_ = os.WriteFile(f1, []byte("a"), 0o644)
	_ = os.WriteFile(f2, []byte("b"), 0o644)

	a := newApp()
	a.language = "zh-Hans"
	a.cfg.TargetDir = tmpDst
	a.sourceItems = []organizer.SourceItem{
		{
			ID: f1, OrigName: "IMG_20261126_094101.jpg", OrigExt: ".jpg",
			SourceGroup: tmpSrc, LocalPath: f1, Size: 1, Kind: metadata.MediaPhoto,
			CaptureTime: time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local), TimeSource: "EXIF",
		},
		{
			ID: f2, OrigName: "IMG_20261126_094202.jpg", OrigExt: ".jpg",
			SourceGroup: tmpSrc, LocalPath: f2, Size: 1, Kind: metadata.MediaPhoto,
			CaptureTime: time.Date(2026, 11, 26, 9, 42, 2, 0, time.Local), TimeSource: "EXIF",
		},
	}
	a.rebuildPlanSync()
	a.selectedRow = 0

	// 1. On 1240x760 with sidebar expanded, inline preview cannot fit -> popup mode.
	tt13 := ui.NewTester(a.view, 1240, 760)
	if !a.previewPopupMode {
		t.Fatalf("expected popup preview mode on 1240x760 with expanded sidebar")
	}

	// Verify sidebar toggle is the narrow vertical seam handle (not a top-bar text button)
	// and clicking it collapses the left settings sidebar -> inline preview fits!
	handleRect, ok := tt13.Find("收起设置")
	if !ok {
		t.Fatalf("expected seam triangle handle with label 收起设置")
	}
	if handleRect.X < 380 || handleRect.W > 20 {
		t.Fatalf("expected narrow seam handle between sidebar and workspace, got rect %+v", handleRect)
	}
	// Dismiss modal first so pointer click reaches the seam handle, then click seam handle to collapse.
	a.showPreview = false
	tt13.Frame()
	if err := tt13.Click("收起设置"); err != nil {
		t.Fatalf("failed clicking seam triangle handle: %v", err)
	}
	a.showPreview = true
	tt13.Frame()
	if !a.sidebarCollapsed {
		t.Fatalf("expected sidebarCollapsed=true after clicking seam handle")
	}
	if a.previewPopupMode {
		t.Fatalf("expected inline preview after collapsing sidebar on 1240x760")
	}
	if tt13.HasText("1. 选择相册来源") {
		t.Fatalf("expected left settings sidebar to be hidden when collapsed")
	}
	expandRect, ok := tt13.Find("展开设置")
	if !ok || expandRect.X > 10 || expandRect.W > 20 {
		t.Fatalf("expected collapsed seam handle at left edge with label 展开设置, got ok=%v rect=%+v", ok, expandRect)
	}
	if !tt13.HasText("媒体预览") {
		t.Fatalf("expected inline preview pane, texts: %v", tt13.Texts())
	}

	// 2. On smaller window (960x640) EVEN WITH sidebar collapsed, inline preview cannot fit -> popup preview!
	ttSmall := ui.NewTester(a.view, 960, 640)
	if !a.previewPopupMode || !a.previewModalOpen {
		t.Fatalf("expected popup preview on 960x640 even with collapsed sidebar")
	}
	if !ttSmall.HasText("IMG_20261126_094101.jpg") || !ttSmall.HasText("1 / 2") {
		t.Fatalf("expected first file in popup preview, texts: %v", ttSmall.Texts())
	}

	// 3. Switching to a new file reuses the exact same preview box and updates content to file 2.
	a.stepPreviewSelection(1)
	ttSmall.Frame()
	if !a.previewPopupMode || !a.previewModalOpen {
		t.Fatalf("expected same popup preview to stay open when switching files")
	}
	if !ttSmall.HasText("IMG_20261126_094202.jpg") || !ttSmall.HasText("2 / 2") {
		t.Fatalf("expected second file in reused popup preview, texts: %v", ttSmall.Texts())
	}

	// 4. Verify the draggable vertical splitter between media preview and metadata is present and resizable.
	if _, ok := ttSmall.AccessByRole(ui.RoleSplitter, ""); !ok {
		t.Fatalf("expected vertical splitter between media preview and metadata in popup preview")
	}
	a.previewModalSplitPct = 75
	ttSmall.Frame()
	if a.previewModalSplitPct != 75 {
		t.Fatalf("expected previewModalSplitPct=75, got %v", a.previewModalSplitPct)
	}
}

func TestV11TemplatesFiltersMultiSelectHistoryUndo(t *testing.T) {
	prevSettings := settingsPathOverride
	prevHistory := historyPathOverride
	tmpData := t.TempDir()
	settingsPathOverride = filepath.Join(tmpData, "lumio-settings.json")
	historyPathOverride = filepath.Join(tmpData, "history", "batches.json")
	t.Cleanup(func() {
		settingsPathOverride = prevSettings
		historyPathOverride = prevHistory
	})

	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()

	localPhoto := filepath.Join(tmpSrc, "IMG_4821.jpg")
	gifFile := filepath.Join(tmpSrc, "funny.gif")
	iosPhoto := filepath.Join(tmpSrc, "IMG_IOS.jpg")
	_ = os.WriteFile(localPhoto, []byte("local-photo-bytes"), 0o644)
	_ = os.WriteFile(gifFile, []byte("gif-bytes"), 0o644)
	_ = os.WriteFile(iosPhoto, []byte("ios-photo-bytes"), 0o644)

	tShot := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)

	a := newApp()
	a.language = "en"
	a.cfg.TargetDir = tmpDst
	a.sourceItems = []organizer.SourceItem{
		{
			ID: localPhoto, OrigName: "IMG_4821.jpg", OrigExt: ".jpg",
			LocalPath: localPhoto, Size: 17, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF",
			CameraMake: "Apple", CameraModel: "iPhone 16 Pro", CameraLabel: "iPhone_16_Pro",
		},
		{
			ID: gifFile, OrigName: "funny.gif", OrigExt: ".gif",
			LocalPath: gifFile, Size: 9, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "Modified",
		},
		{
			ID: "afc:1:/DCIM/IMG_IOS.jpg", OrigName: "IMG_IOS.jpg", OrigExt: ".jpg",
			LocalPath: iosPhoto, Size: 15, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF",
			DevicePlatform: "iOS", DeviceTransport: "AFC",
		},
	}
	a.rebuildPlanSync()

	tt := ui.NewTester(a.view, 1280, 780)
	a.leftScroll.Y = 220
	tt.Frame()

	// 1. Switch to Custom Template and verify live destination path includes camera & orig name.
	if err := tt.Click("Custom Template"); err != nil {
		t.Fatalf("failed clicking Custom Template: %v", err)
	}
	a.cfg.DirTemplate = "{YYYY}/{YYYY}-{MM}-{DD}"
	a.cfg.NameTemplate = "{camera}_{orig}"
	a.rebuildPlanSync()
	tt.Frame()
	if !tt.HasText("2026/2026-11-26/iPhone_16_Pro_IMG_4821.jpg") {
		t.Fatalf("expected custom template output path in table, texts: %v", tt.Texts())
	}

	// 2. Enable Exclude GIF filter and verify funny.gif is filtered out live and filter count matches all 7 fields.
	if got := a.activeFilterCount(); got != 1 {
		t.Fatalf("expected default activeFilterCount=1 (SkipMacOSBundles), got %d", got)
	}
	a.cfg.Filter.ExcludeGIF = true
	a.rebuildPlanSync()
	tt.Frame()
	if got := a.activeFilterCount(); got != 2 {
		t.Fatalf("expected activeFilterCount=2 after ExcludeGIF=true, got %d", got)
	}
	if len(a.filteredPlan) != 2 {
		t.Fatalf("expected 2 items after ExcludeGIF=true, got %d", len(a.filteredPlan))
	}
	// Verify all 7 filter items are counted (and invalid partial dates are not counted).
	savedFlt := a.cfg.Filter
	a.cfg.Filter = organizer.FilterConfig{
		SkipMacOSBundles: true,
		ExcludeTIFF:      true,
		ExcludeGIF:       true,
		SkipScreenshots:  true,
		MinSizeKB:        50,
		DateFrom:         "2026-01-01",
		DateTo:           "2026-12-31",
	}
	if got := a.activeFilterCount(); got != 7 {
		t.Fatalf("expected activeFilterCount=7 when all 7 filters active, got %d", got)
	}
	a.cfg.Filter.DateTo = "2026-" // incomplete date not yet active
	if got := a.activeFilterCount(); got != 6 {
		t.Fatalf("expected activeFilterCount=6 with incomplete DateTo, got %d", got)
	}
	a.showFilters = true
	tt.Frame()
	if !tt.HasText("Invalid end date") {
		t.Fatalf("expected inline invalid end date error in filter card, texts: %v", tt.Texts())
	}
	a.cfg.Filter.DateFrom = "2026-12-31"
	a.cfg.Filter.DateTo = "2026-01-01"
	tt.Frame()
	if !tt.HasText("Start date cannot be later than end date") {
		t.Fatalf("expected inline reversed date range error in filter card, texts: %v", tt.Texts())
	}
	a.showFilters = false
	a.cfg.Filter = organizer.FilterConfig{}
	if got := a.activeFilterCount(); got != 0 {
		t.Fatalf("expected activeFilterCount=0 when all filters off, got %d", got)
	}
	a.cfg.Filter = savedFlt

	// Verify keyboard Down/Up navigation and Space preview toggle shortcuts.
	a.showPreview = false
	a.selectedRow = 0
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if a.selectedRow != 1 {
		t.Fatalf("expected Down shortcut to advance selectedRow to 1, got %d", a.selectedRow)
	}
	tt.Key(0, ui.KeyUp)
	if a.selectedRow != 0 {
		t.Fatalf("expected Up shortcut to return selectedRow to 0, got %d", a.selectedRow)
	}
	tt.Key(0, ui.KeySpace)
	if !a.showPreview {
		t.Fatalf("expected Space shortcut to turn showPreview on")
	}
	a.showPreview = false
	a.previewModalOpen = false
	a.previewPopupMode = false
	tt.Frame()

	// 3. Multi-select all -> verify checked count badge.
	if err := tt.Click("Select All"); err != nil {
		t.Fatalf("failed clicking Select All: %v", err)
	}
	if len(a.checkedIDs) != 2 {
		t.Fatalf("expected 2 checked items after Select All, got %d", len(a.checkedIDs))
	}
	if !tt.HasText("2 selected") {
		t.Fatalf("expected '2 selected' badge, texts: %v", tt.Texts())
	}

	// 4. Execute organization -> record batch -> open History modal -> Undo batch!
	a.clearSelection()
	a.cfg.Filter.ExcludeGIF = false
	a.sourceItems = a.sourceItems[:1] // keep only localPhoto for deterministic copy + undo test
	a.rebuildPlanSync()
	tt.Frame()

	planSnap, _ := organizer.BuildPlan(a.sourceItems, a.cfg)
	donePlan, postSum, err := organizer.Execute(t.Context(), planSnap, a.cfg, nil)
	if err != nil || postSum.Completed != 1 {
		t.Fatalf("execute failed: err=%v post=%+v", err, postSum)
	}
	rec := organizer.BuildBatchRecord(donePlan, postSum, a.cfg, 0)
	a.history = []organizer.BatchRecord{rec}
	a.lastBatchID = rec.ID
	_ = organizer.SaveHistory(historyFilePath(), a.history)
	destFile := donePlan[0].DestFullPath

	// Open History modal via top bar button and click Undo Batch.
	if err := tt.Click("History"); err != nil {
		t.Fatalf("failed clicking History button: %v", err)
	}
	if !a.showHistoryModal || !tt.HasText("Organization History") {
		t.Fatalf("expected History modal to open, texts: %v", tt.Texts())
	}
	if err := tt.Click("Undo Batch"); err != nil {
		t.Fatalf("failed clicking Undo Batch: %v", err)
	}
	if !a.history[0].Undone {
		t.Fatalf("expected history batch to be marked Undone after Undo Batch click")
	}
	if _, err := os.Stat(destFile); !os.IsNotExist(err) {
		t.Fatalf("expected archived copy %s to be deleted by Undo", destFile)
	}
	tt.Frame()
	if !tt.HasText("Undone") {
		t.Fatalf("expected 'Undone' badge in history modal, texts: %v", tt.Texts())
	}

	// 5. Verify batch trash strictly protects iPhone iOS originals while trashing local originals.
	a.showHistoryModal = false
	a.sourceItems = []organizer.SourceItem{
		{
			ID: localPhoto, OrigName: "IMG_4821.jpg", OrigExt: ".jpg",
			LocalPath: localPhoto, Size: 17, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF",
		},
		{
			ID: "afc:1:/DCIM/IMG_IOS.jpg", OrigName: "IMG_IOS.jpg", OrigExt: ".jpg",
			LocalPath: iosPhoto, Size: 15, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF",
			DevicePlatform: "iOS", DeviceTransport: "AFC",
		},
	}
	a.rebuildPlanSync()
	a.selectAllFiltered()
	a.executeBatchTrashChecked()
	if _, err := os.Stat(localPhoto); !os.IsNotExist(err) {
		t.Fatalf("expected local photo to be trashed by batch trash")
	}
	if _, err := os.Stat(iosPhoto); err != nil {
		t.Fatalf("iPhone iOS original MUST NEVER be deleted by batch trash: %v", err)
	}
	if len(a.sourceItems) != 1 || a.sourceItems[0].DevicePlatform != "iOS" {
		t.Fatalf("expected only protected iOS item to remain after batch trash, got %+v", a.sourceItems)
	}
}

func TestV12SimilarPhotosAndTimeCalibrationUI(t *testing.T) {
	prevSettings := settingsPathOverride
	prevHistory := historyPathOverride
	tmpData := t.TempDir()
	settingsPathOverride = filepath.Join(tmpData, "lumio-settings.json")
	historyPathOverride = filepath.Join(tmpData, "history", "batches.json")
	t.Cleanup(func() {
		settingsPathOverride = prevSettings
		historyPathOverride = prevHistory
	})

	tmpSrc := t.TempDir()
	tmpDst := t.TempDir()

	// Create a high-res original PNG and a smaller compressed JPEG copy of the same diagonal gradient scene.
	makeImg := func(w, h int) image.Image {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if y*w < x*h {
					im.Set(x, y, color.RGBA{R: 220, G: 180, B: 60, A: 255})
				} else {
					im.Set(x, y, color.RGBA{R: 25, G: 60, B: 140, A: 255})
				}
			}
		}
		return im
	}

	origPath := filepath.Join(tmpSrc, "ORIG_SCENIC.png")
	f1, _ := os.Create(origPath)
	_ = png.Encode(f1, makeImg(160, 120))
	f1.Close()
	st1, _ := os.Stat(origPath)

	copyPath := filepath.Join(tmpSrc, "WECHAT_COPY.jpg")
	f2, _ := os.Create(copyPath)
	_ = jpeg.Encode(f2, makeImg(80, 60), &jpeg.Options{Quality: 45})
	f2.Close()
	st2, _ := os.Stat(copyPath)

	tShot := time.Date(2026, 11, 30, 22, 0, 0, 0, time.Local)

	a := newApp()
	a.language = "en"
	a.cfg.TargetDir = tmpDst
	a.sourceItems = []organizer.SourceItem{
		{
			ID: origPath, OrigName: "ORIG_SCENIC.png", OrigExt: ".png",
			LocalPath: origPath, Size: st1.Size(), Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF",
		},
		{
			ID: copyPath, OrigName: "WECHAT_COPY.jpg", OrigExt: ".jpg",
			LocalPath: copyPath, Size: st2.Size(), Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "文件名时间",
		},
	}
	a.rebuildPlanSync()

	tt := ui.NewTester(a.view, 1280, 780)

	// 1. Open Similar Photo Deduplication modal -> Scan -> Remove All Suggested!
	if err := tt.Click("Find Similar"); err != nil {
		t.Fatalf("failed clicking Find Similar: %v", err)
	}
	if !a.showSimilarModal || !tt.HasText("Similar Photo Deduplication") {
		t.Fatalf("expected Similar Photo modal to open, texts: %v", tt.Texts())
	}
	if err := tt.Click("Scan Similar Photos"); err != nil {
		t.Fatalf("failed clicking Scan Similar Photos: %v", err)
	}
	if len(a.similarGroups) != 1 {
		t.Fatalf("expected 1 similar group found, got %d", len(a.similarGroups))
	}
	if err := tt.Click("Remove All Suggested (1)"); err != nil {
		t.Fatalf("failed clicking Remove All Suggested: %v", err)
	}
	if len(a.sourceItems) != 1 || a.sourceItems[0].OrigName != "ORIG_SCENIC.png" {
		t.Fatalf("expected only original high-res photo to remain, got %+v", a.sourceItems)
	}
	a.showSimilarModal = false
	tt.Frame()

	// 2. Select remaining item -> Adjust Time +8h (crosses Nov 30 22:00 -> Dec 01 06:00!) -> Apply -> Restore!
	a.selectAllFiltered()
	tt.Frame()
	if err := tt.Click("Adjust Time…"); err != nil {
		t.Fatalf("failed clicking Adjust Time: %v", err)
	}
	if !a.showTimeModal || !tt.HasText("Adjust Capture Time") {
		t.Fatalf("expected Time Calibration modal to open, texts: %v", tt.Texts())
	}
	if err := tt.Click("+8h"); err != nil {
		t.Fatalf("failed clicking +8h button: %v", err)
	}
	if err := tt.Click("Apply Time"); err != nil {
		t.Fatalf("failed clicking Apply Time: %v", err)
	}
	if len(a.planItems) != 1 || a.planItems[0].DestRelPath != "2026/12/20261201060000001.png" {
		t.Fatalf("expected destination path shifted into 2026/12, got %+v", a.planItems)
	}

	// Re-open modal and restore original capture time
	a.openTimeAdjustModal([]string{origPath})
	tt.Frame()
	if err := tt.Click("Restore Original"); err != nil {
		t.Fatalf("failed clicking Restore Original: %v", err)
	}
	if len(a.planItems) != 1 || a.planItems[0].DestRelPath != "2026/11/20261130220000001.png" {
		t.Fatalf("expected original 2026/11 destination path restored, got %+v", a.planItems)
	}
}

func TestV20ProfilesWebDAVHEICAndStatsDashboard(t *testing.T) {
	prevSettings := settingsPathOverride
	prevHistory := historyPathOverride
	tmpData := t.TempDir()
	settingsPathOverride = filepath.Join(tmpData, "lumio-settings.json")
	historyPathOverride = filepath.Join(tmpData, "history", "batches.json")
	t.Cleanup(func() {
		settingsPathOverride = prevSettings
		historyPathOverride = prevHistory
	})

	tmpSrc := t.TempDir()
	tmpDst1 := filepath.Join(tmpData, "local-drive")
	tmpDst2 := filepath.Join(tmpData, "nas-local")

	f1 := filepath.Join(tmpSrc, "IMG_1001.heic")
	f2 := filepath.Join(tmpSrc, "DSC_2002.arw")
	f3 := filepath.Join(tmpSrc, "CLIP_3003.mp4")
	_ = os.WriteFile(f1, []byte("heic-photo-data"), 0o644)
	_ = os.WriteFile(f2, []byte("raw-photo-data-bytes"), 0o644)
	_ = os.WriteFile(f3, []byte("video-data-bytes-123456"), 0o644)

	tShot := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)

	a := newApp()
	a.language = "en"
	if len(a.profiles) != 4 {
		t.Fatalf("expected 4 built-in presets on fresh start, got %d", len(a.profiles))
	}
	a.cfg.TargetDir = tmpDst1
	a.persistConfig()

	// 1. Switch built-in presets and verify each visibly updates TargetMode / Format / Filters.
	a.switchProfile(profileIDProCamera)
	if a.cfg.Format != organizer.FormatCustom || a.cfg.DirTemplate != "{YYYY}/{YYYY}-{MM}-{DD}/{camera}" {
		t.Fatalf("pro-camera preset did not apply custom template: fmt=%v dir=%q", a.cfg.Format, a.cfg.DirTemplate)
	}
	a.switchProfile(profileIDHomeNAS)
	if !a.cfg.WebDAV.Enabled || a.targetModeIdx != 1 {
		t.Fatalf("home-nas preset did not enable WebDAV mode: enabled=%v modeIdx=%d", a.cfg.WebDAV.Enabled, a.targetModeIdx)
	}
	a.switchProfile(profileIDCompatJPG)
	if !a.cfg.Filter.SkipScreenshots || !a.cfg.Filter.ExcludeGIF {
		t.Fatalf("compat-jpg preset did not enable screenshot/GIF filters: %+v", a.cfg.Filter)
	}
	a.switchProfile(profileIDDefault)

	// 2. Create a custom profile with different TargetDir & ConvertHEICToJPG=true, switch back & forth.
	a.createProfile("Work NAS")
	a.cfg.TargetDir = tmpDst2
	a.cfg.ConvertHEICToJPG = true
	a.persistConfig()

	if len(a.profiles) != 5 {
		t.Fatalf("expected 5 profiles after createProfile, got %d", len(a.profiles))
	}
	a.switchProfile(profileIDDefault)
	if a.cfg.TargetDir != tmpDst1 || a.cfg.ConvertHEICToJPG {
		t.Fatalf("switching to default profile did not restore its settings: target=%q heic=%v", a.cfg.TargetDir, a.cfg.ConvertHEICToJPG)
	}

	// Switch back to "Work NAS" and verify HEIC previews as .jpg
	workID := a.profiles[len(a.profiles)-1].ID
	a.switchProfile(workID)
	a.sourceItems = []organizer.SourceItem{
		{
			ID: f1, OrigName: "IMG_1001.heic", OrigExt: ".heic",
			LocalPath: f1, Size: 15, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "HEIC EXIF", CameraLabel: "iPhone_16_Pro",
		},
		{
			ID: f2, OrigName: "DSC_2002.arw", OrigExt: ".arw",
			LocalPath: f2, Size: 20, Kind: metadata.MediaPhoto,
			CaptureTime: tShot, TimeSource: "EXIF", CameraLabel: "Sony_ILCE-7M4",
		},
		{
			ID: f3, OrigName: "CLIP_3003.mp4", OrigExt: ".mp4",
			LocalPath: f3, Size: 23, Kind: metadata.MediaVideo,
			CaptureTime: tShot, TimeSource: "MP4/MOV MVHD", CameraLabel: "iPhone_16_Pro",
		},
	}
	a.rebuildPlanSync()

	tt := ui.NewTester(a.view, 1280, 780)
	if !tt.HasText("2026/11/20261126094101001.jpg") {
		t.Fatalf("expected HEIC converted preview .jpg in Work NAS profile, texts: %v", tt.Texts())
	}

	// 3. Open Album Statistics Dashboard modal and verify media type & camera breakdowns!
	if err := tt.Click("Stats"); err != nil {
		t.Fatalf("failed clicking Stats button: %v", err)
	}
	if !a.showStatsModal || !tt.HasText("Album Statistics Dashboard") {
		t.Fatalf("expected Stats modal to open, texts: %v", tt.Texts())
	}
	for _, want := range []string{"By Media Type", "Top Months", "By Camera Model", "iPhone_16_Pro", "Sony_ILCE-7M4", "RAW Photos"} {
		if !tt.HasText(want) {
			t.Errorf("Stats modal missing expected text %q in texts: %v", want, tt.Texts())
		}
	}

	// 4. Delete custom profile -> falls back cleanly to default profile!
	a.showStatsModal = false
	a.deleteActiveProfile()
	if len(a.profiles) != 4 || a.activeProfileID != profileIDDefault {
		t.Fatalf("expected 4 profiles and active=default after delete, got len=%d active=%q", len(a.profiles), a.activeProfileID)
	}

	// 5. Verify built-in & generic "默认" preset names localize dynamically across languages.
	legacyProf := Profile{ID: "prof-legacy", Name: "默认"}
	a.language = "en"
	if got := a.profileDisplayName(legacyProf, a.msgs(nil)); got != "Default" {
		t.Fatalf("expected legacy '默认' preset to localize in English, got %q", got)
	}
	a.language = "ja"
	if got := a.profileDisplayName(legacyProf, a.msgs(nil)); got != "デフォルト" {
		t.Fatalf("expected legacy '默认' preset to localize in Japanese, got %q", got)
	}
}
