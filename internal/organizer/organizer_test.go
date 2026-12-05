package organizer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"lumio/internal/index"
	"lumio/internal/storage"
)

func writeDummyFile(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if !mtime.IsZero() {
		_ = os.Chtimes(path, mtime, mtime)
	}
}

func TestBuildPlanAndExecuteBothFormats(t *testing.T) {
	srcDir := t.TempDir()
	dstDateTime := t.TempDir()
	dstDateOnly := t.TempDir()

	// Create out-of-order photos & videos + a Live Photo pair + an exact duplicate:
	// 1. Jan 2026 photo
	tJan := time.Date(2026, 1, 5, 8, 30, 0, 0, time.Local)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_20260105_083000.jpg"), "jan-photo-unique", tJan)

	// 2. Nov 26 2026, two burst photos in the exact same second (09:41:01)
	tNov1 := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_20261126_094101_B.jpg"), "nov-burst-b", tNov1)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_20261126_094101_A.jpg"), "nov-burst-a", tNov1)

	// 3. Duplicate of burst A under another filename
	writeDummyFile(t, filepath.Join(srcDir, "copy_of_a.jpg"), "nov-burst-a", tNov1)

	// 4. Nov 26 2026 later that morning (10:15:09) — Apple Live Photo pair (.HEIC + .MOV)
	tLive := time.Date(2026, 11, 26, 10, 15, 9, 0, time.Local)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_8888.HEIC"), "live-heic-bytes", tLive)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_8888.MOV"), "live-mov-bytes", tLive)

	items, err := ScanLocalPaths(context.Background(), []string{srcDir}, dstDateTime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 scanned items, got %d", len(items))
	}

	// Case A: FormatDateTimeSeq (YYYYMMDDHHmmss<seq>, e.g. 20261126094101001)
	cfgDT := Config{
		TargetDir:      dstDateTime,
		Format:         FormatDateTimeSeq,
		Action:         ActionCopy,
		SkipDuplicates: true,
		PairLivePhotos: true,
	}
	planDT, sumDT := BuildPlan(items, cfgDT)
	if sumDT.Duplicates != 1 || sumDT.LivePairs != 1 || sumDT.YearMonths != 2 {
		t.Fatalf("unexpected summary for FormatDateTimeSeq: %+v", sumDT)
	}

	execPlanDT, postDT, err := Execute(context.Background(), planDT, cfgDT, nil)
	if err != nil {
		t.Fatal(err)
	}
	if postDT.Completed != 5 || postDT.Failed != 0 {
		t.Fatalf("unexpected execute summary: %+v (items: %+v)", postDT, execPlanDT)
	}

	expectedDTFiles := []string{
		filepath.Join(dstDateTime, "2026", "01", "20260105083000001.jpg"),
		filepath.Join(dstDateTime, "2026", "11", "20261126094101001.jpg"),
		filepath.Join(dstDateTime, "2026", "11", "20261126094101002.jpg"),
		filepath.Join(dstDateTime, "2026", "11", "20261126101509001.heic"),
		filepath.Join(dstDateTime, "2026", "11", "20261126101509001.mov"),
	}
	for _, wantPath := range expectedDTFiles {
		if _, err := os.Stat(wantPath); err != nil {
			t.Errorf("missing expected output file %s: %v", wantPath, err)
		}
	}

	// Case B: FormatDateSeq (YYYYMMDD<seq>, e.g. 20261126001, 20261126002, 20261126003)
	cfgD := Config{
		TargetDir:      dstDateOnly,
		Format:         FormatDateSeq,
		Action:         ActionCopy,
		SkipDuplicates: true,
		PairLivePhotos: true,
	}
	planD, _ := BuildPlan(items, cfgD)
	_, postD, err := Execute(context.Background(), planD, cfgD, nil)
	if err != nil || postD.Completed != 5 {
		t.Fatalf("FormatDateSeq execute failed: err=%v, summary=%+v", err, postD)
	}

	expectedDateFiles := []string{
		filepath.Join(dstDateOnly, "2026", "01", "20260105001.jpg"),
		filepath.Join(dstDateOnly, "2026", "11", "20261126001.jpg"),
		filepath.Join(dstDateOnly, "2026", "11", "20261126002.jpg"),
		filepath.Join(dstDateOnly, "2026", "11", "20261126003.heic"),
		filepath.Join(dstDateOnly, "2026", "11", "20261126003.mov"),
	}
	for _, wantPath := range expectedDateFiles {
		if _, err := os.Stat(wantPath); err != nil {
			t.Errorf("missing expected FormatDateSeq file %s: %v", wantPath, err)
		}
	}

	// Incremental import check: adding a new Nov 26 photo should continue at 20261126004.jpg!
	srcDir2 := t.TempDir()
	tNovLater := time.Date(2026, 11, 26, 21, 0, 0, 0, time.Local)
	writeDummyFile(t, filepath.Join(srcDir2, "IMG_20261126_210000.jpg"), "nov-evening-new", tNovLater)
	items2, err := ScanLocalPaths(context.Background(), []string{srcDir2}, dstDateOnly, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan2, _ := BuildPlan(items2, cfgD)
	if len(plan2) != 1 || plan2[0].DestName != "20261126004.jpg" {
		t.Fatalf("incremental sequence expected 20261126004.jpg, got %+v", plan2)
	}
}

func TestMacOSBundleSkippingAndScanFilters(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	t1 := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)
	t2 := time.Date(2026, 8, 20, 14, 0, 0, 0, time.Local)

	// Regular photo inside normal dir
	writeDummyFile(t, filepath.Join(srcDir, "Album", "photo.jpg"), string(make([]byte, 4096)), t1)
	// Photo inside macOS .photoslibrary and .app bundles (must be skipped by default)
	writeDummyFile(t, filepath.Join(srcDir, "Photos Library.photoslibrary", "originals", "inner.jpg"), "bundle-img", t1)
	writeDummyFile(t, filepath.Join(srcDir, "Sample.app", "Contents", "Resources", "icon.png"), "app-img", t1)
	// Filterable files: TIFF, GIF, Screenshot, tiny file, out-of-range date
	writeDummyFile(t, filepath.Join(srcDir, "Album", "scan.tiff"), string(make([]byte, 4096)), t1)
	writeDummyFile(t, filepath.Join(srcDir, "Album", "anim.gif"), string(make([]byte, 4096)), t1)
	writeDummyFile(t, filepath.Join(srcDir, "Album", "Screenshot 2026-05-10.png"), string(make([]byte, 4096)), t1)
	writeDummyFile(t, filepath.Join(srcDir, "Album", "tiny.jpg"), "small", t1)
	writeDummyFile(t, filepath.Join(srcDir, "Album", "august.jpg"), string(make([]byte, 4096)), t2)

	// Default scan skips macOS bundles (.photoslibrary & .app) -> 6 files in Album
	items, err := ScanLocalPaths(context.Background(), []string{srcDir}, dstDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 items with macOS bundles skipped, got %d", len(items))
	}

	// Disabling SkipMacOSBundles includes the 2 bundle files -> 8 files
	noBundleSkip := FilterConfig{SkipMacOSBundles: false}
	allItems, err := ScanLocalPathsWithFilter(context.Background(), []string{srcDir}, dstDir, noBundleSkip, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(allItems) != 8 {
		t.Fatalf("expected 8 items when SkipMacOSBundles=false, got %d", len(allItems))
	}

	// Apply live filters: exclude TIFF, GIF, screenshots, min 2KB, date May 2026 only -> only photo.jpg passes!
	cfg := Config{
		TargetDir: dstDir,
		Format:    FormatDateTimeSeq,
		Filter: FilterConfig{
			SkipMacOSBundles: true,
			ExcludeTIFF:      true,
			ExcludeGIF:       true,
			SkipScreenshots:  true,
			MinSizeKB:        2,
			DateFrom:         "2026-05-01",
			DateTo:           "2026-05-31",
		},
	}
	plan, _ := BuildPlan(items, cfg)
	if len(plan) != 1 || plan[0].Source.OrigName != "photo.jpg" {
		t.Fatalf("expected only photo.jpg after filters, got %+v", plan)
	}

	// Verify strict calendar & range validation for FilterConfig dates.
	if st := ValidateFilterDates(FilterConfig{DateFrom: "2026-02-30"}); st != FilterDateInvalidFrom {
		t.Fatalf("expected invalid start date for 2026-02-30, got %v", st)
	}
	if st := ValidateFilterDates(FilterConfig{DateFrom: "2026-1-5"}); st != FilterDateInvalidFrom {
		t.Fatalf("expected strict YYYY-MM-DD check for 2026-1-5, got %v", st)
	}
	if st := ValidateFilterDates(FilterConfig{DateFrom: "2026-05-01", DateTo: "2026-13-01"}); st != FilterDateInvalidTo {
		t.Fatalf("expected invalid end date for 2026-13-01, got %v", st)
	}
	if st := ValidateFilterDates(FilterConfig{DateFrom: "2026-12-01", DateTo: "2026-01-01"}); st != FilterDateRangeReversed {
		t.Fatalf("expected reversed range error when DateFrom > DateTo, got %v", st)
	}
	if st := ValidateFilterDates(FilterConfig{DateFrom: "2026-05-01", DateTo: "2026-05-01"}); st != FilterDateOK {
		t.Fatalf("expected same-day range to be valid, got %v", st)
	}
}

func TestCustomDirectoryAndNamingTemplates(t *testing.T) {
	if err := ValidateTemplates("{YYYY}/{MM}", ""); err == nil {
		t.Fatal("expected empty filename template to fail validation")
	}
	if err := ValidateTemplates("../escape", "{orig}"); err == nil {
		t.Fatal("expected '..' in dir template to fail validation")
	}
	if err := ValidateTemplates("{YYYY}/{MM}", "a/b"); err == nil {
		t.Fatal("expected slash in filename template to fail validation")
	}
	if err := ValidateTemplates("{YYYY}/{YYYY}-{MM}-{DD}", "{camera}_{orig}_{seq}"); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	srcDir := t.TempDir()
	dstDir := t.TempDir()
	tShot := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
	p1 := filepath.Join(srcDir, "IMG_4821.jpg")
	p2 := filepath.Join(srcDir, "IMG_4822.jpg")
	writeDummyFile(t, p1, "cam-photo-1", tShot)
	writeDummyFile(t, p2, "cam-photo-2", tShot)

	items := []SourceItem{
		{
			ID: p1, OrigName: "IMG_4821.jpg", OrigExt: ".jpg",
			LocalPath: p1, Size: 11, CaptureTime: tShot,
			CameraMake: "Apple", CameraModel: "iPhone 16 Pro", CameraLabel: "iPhone_16_Pro",
		},
		{
			ID: p2, OrigName: "IMG_4822.jpg", OrigExt: ".jpg",
			LocalPath: p2, Size: 11, CaptureTime: tShot,
			CameraMake: "Sony", CameraModel: "A7M4", CameraLabel: "Sony_A7M4",
		},
	}

	cfg := Config{
		TargetDir:      dstDir,
		Format:         FormatCustom,
		DirTemplate:    "{YYYY}/{YYYY}-{MM}-{DD}/{camera}",
		NameTemplate:   "{YYYY}{MM}{DD}_{orig}_{seq}",
		Action:         ActionCopy,
		SkipDuplicates: true,
	}

	sample := FormatSamplePath(cfg, tShot, 1)
	if sample != "2026/2026-11-26/iPhone_16_Pro/20261126_IMG_4821_001.jpg" {
		t.Fatalf("unexpected sample path: %s", sample)
	}

	plan, sum := BuildPlan(items, cfg)
	if sum.YearMonths != 2 {
		t.Fatalf("expected 2 distinct custom destination directories, got %d", sum.YearMonths)
	}
	execPlan, post, err := Execute(context.Background(), plan, cfg, nil)
	if err != nil || post.Completed != 2 {
		t.Fatalf("custom template execute failed: err=%v post=%+v", err, post)
	}
	want1 := filepath.Join(dstDir, "2026", "2026-11-26", "iPhone_16_Pro", "20261126_IMG_4821_001.jpg")
	want2 := filepath.Join(dstDir, "2026", "2026-11-26", "Sony_A7M4", "20261126_IMG_4822_001.jpg")
	for _, wp := range []string{want1, want2} {
		if _, err := os.Stat(wp); err != nil {
			t.Errorf("missing expected custom output %s: %v (plan=%+v)", wp, err, execPlan)
		}
	}
}

func TestTransactionHistoryAndSafeUndo(t *testing.T) {
	// 1. Copy mode: Execute -> BuildBatchRecord -> Save/Load -> Undo removes unchanged copy,
	//    skips externally modified copy, and preserves non-reversible staged files.
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	histPath := filepath.Join(t.TempDir(), "history", "batches.json")
	tShot := time.Date(2026, 7, 4, 10, 0, 0, 0, time.Local)

	f1 := filepath.Join(srcDir, "IMG_20260704_100000_1.jpg")
	f2 := filepath.Join(srcDir, "IMG_20260704_100000_2.jpg")
	fStaged := filepath.Join(srcDir, "IMG_20260704_100000_3.jpg")
	writeDummyFile(t, f1, "copy-unchanged", tShot)
	writeDummyFile(t, f2, "copy-will-be-modified", tShot)
	writeDummyFile(t, fStaged, "staged-only-copy", tShot)

	items := []SourceItem{
		{ID: f1, OrigName: filepath.Base(f1), OrigExt: ".jpg", LocalPath: f1, Size: 14, CaptureTime: tShot},
		{ID: f2, OrigName: filepath.Base(f2), OrigExt: ".jpg", LocalPath: f2, Size: 21, CaptureTime: tShot},
		{ID: fStaged, OrigName: filepath.Base(fStaged), OrigExt: ".jpg", LocalPath: fStaged, Size: 16, CaptureTime: tShot, DeleteStaged: true},
	}

	cfgCopy := Config{TargetDir: dstDir, Format: FormatDateTimeSeq, Action: ActionCopy, SkipDuplicates: true}
	plan, _ := BuildPlan(items, cfgCopy)
	donePlan, post, err := Execute(context.Background(), plan, cfgCopy, nil)
	if err != nil || post.Completed != 3 {
		t.Fatalf("copy execute failed: err=%v post=%+v", err, post)
	}

	rec := BuildBatchRecord(donePlan, post, cfgCopy, 0)
	if rec.ReversibleCount() != 2 {
		t.Fatalf("expected 2 reversible entries (staged item must be protected), got %d", rec.ReversibleCount())
	}

	if err := SaveHistory(histPath, []BatchRecord{rec}); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadHistory(histPath)
	if err != nil || len(loaded) != 1 || loaded[0].ID != rec.ID {
		t.Fatalf("LoadHistory mismatch: err=%v loaded=%+v", err, loaded)
	}

	// Tamper with the 2nd archived copy externally -> Undo must skip it safely!
	var dest1, dest2, dest3 string
	for _, it := range donePlan {
		switch it.Source.ID {
		case f1:
			dest1 = it.DestFullPath
		case f2:
			dest2 = it.DestFullPath
		case fStaged:
			dest3 = it.DestFullPath
		}
	}
	if err := os.WriteFile(dest2, []byte("user-edited-photo"), 0o644); err != nil {
		t.Fatal(err)
	}

	undoSum, err := UndoBatch(context.Background(), loaded[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if undoSum.Reverted != 1 || undoSum.Skipped != 2 || undoSum.Failed != 0 {
		t.Fatalf("unexpected copy undo summary: %+v", undoSum)
	}
	if _, err := os.Stat(dest1); !os.IsNotExist(err) {
		t.Fatalf("expected unchanged copy %s to be removed on undo", dest1)
	}
	if _, err := os.Stat(dest2); err != nil {
		t.Fatalf("expected modified copy %s to be preserved on undo", dest2)
	}
	if _, err := os.Stat(dest3); err != nil {
		t.Fatalf("expected staged-only file %s to be preserved on undo", dest3)
	}

	// 2. Move mode: Execute -> Undo restores file to original path and prunes empty target dirs!
	moveSrcDir := t.TempDir()
	moveDstDir := t.TempDir()
	mf := filepath.Join(moveSrcDir, "IMG_20260704_110000.jpg")
	writeDummyFile(t, mf, "move-payload", tShot)
	mItems := []SourceItem{
		{ID: mf, OrigName: filepath.Base(mf), OrigExt: ".jpg", LocalPath: mf, Size: 12, CaptureTime: tShot},
	}
	cfgMove := Config{TargetDir: moveDstDir, Format: FormatDateTimeSeq, Action: ActionMove}
	mPlan, _ := BuildPlan(mItems, cfgMove)
	mDone, mPost, err := Execute(context.Background(), mPlan, cfgMove, nil)
	if err != nil || mPost.Completed != 1 {
		t.Fatalf("move execute failed: err=%v post=%+v", err, mPost)
	}
	if _, err := os.Stat(mf); !os.IsNotExist(err) {
		t.Fatalf("expected original file %s to be moved away", mf)
	}

	mRec := BuildBatchRecord(mDone, mPost, cfgMove, 0)
	mUndo, err := UndoBatch(context.Background(), mRec, nil)
	if err != nil || mUndo.Reverted != 1 || mUndo.Failed != 0 {
		t.Fatalf("move undo failed: err=%v sum=%+v", err, mUndo)
	}
	if _, err := os.Stat(mf); err != nil {
		t.Fatalf("expected moved file to be restored to %s: %v", mf, err)
	}
	if _, err := os.Stat(filepath.Join(moveDstDir, "2026")); !os.IsNotExist(err) {
		t.Fatalf("expected empty 2026/07 subdirectories to be pruned after undo")
	}
}

func TestUniversalCompanionPairingRawAndSidecars(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	tLive := time.Date(2026, 9, 12, 14, 30, 0, 0, time.Local)
	tRaw := time.Date(2026, 9, 12, 15, 0, 0, 0, time.Local)

	// 1. Apple Live Photo + AAE edit sidecar (including IMG_E8888 edited stem matching IMG_8888.AAE)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_E8888.HEIC"), "heic-edited", tLive)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_8888.MOV"), "mov-live", tLive)
	writeDummyFile(t, filepath.Join(srcDir, "IMG_8888.AAE"), "<plist>edit</plist>", tLive)

	// 2. Camera RAW + JPG + double-extension .arw.xmp sidecar
	writeDummyFile(t, filepath.Join(srcDir, "DSC0042.ARW"), "sony-raw-data", tRaw)
	writeDummyFile(t, filepath.Join(srcDir, "DSC0042.JPG"), "sony-jpg-data", tRaw)
	writeDummyFile(t, filepath.Join(srcDir, "DSC0042.ARW.xmp"), "<x:xmpmeta/>", tRaw)

	// Pre-populate a colliding filename in dstDir so the RAW+JPG+XMP group must roll forward to seq 002 together!
	writeDummyFile(t, filepath.Join(dstDir, "2026", "09", "20260912150000001.jpg"), "pre-existing-other", tRaw)

	items, err := ScanLocalPaths(context.Background(), []string{srcDir}, dstDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 scanned items (including .aae and .xmp sidecars), got %d", len(items))
	}

	cfg := Config{
		TargetDir:      dstDir,
		Format:         FormatDateTimeSeq,
		Action:         ActionCopy,
		SkipDuplicates: true,
		PairLivePhotos: true,
	}
	plan, sum := BuildPlan(items, cfg)
	if sum.LivePairs != 2 {
		t.Fatalf("expected 2 companion groups, got %+v", sum)
	}
	_, post, err := Execute(context.Background(), plan, cfg, nil)
	if err != nil || post.Completed != 6 {
		t.Fatalf("companion execute failed: err=%v post=%+v", err, post)
	}

	expected := []string{
		filepath.Join(dstDir, "2026", "09", "20260912143000001.heic"),
		filepath.Join(dstDir, "2026", "09", "20260912143000001.mov"),
		filepath.Join(dstDir, "2026", "09", "20260912143000001.aae"),
		filepath.Join(dstDir, "2026", "09", "20260912150000002.arw"),
		filepath.Join(dstDir, "2026", "09", "20260912150000002.jpg"),
		filepath.Join(dstDir, "2026", "09", "20260912150000002.xmp"),
	}
	for _, want := range expected {
		if _, err := os.Stat(want); err != nil {
			t.Errorf("missing expected paired output %s: %v", want, err)
		}
	}
}

func TestTimeAdjustmentWriteEXIF(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	fp := filepath.Join(srcDir, "trip.jpg")
	// Minimal valid JPEG without EXIF
	if err := os.WriteFile(fp, []byte{0xFF, 0xD8, 0xFF, 0xD9}, 0o644); err != nil {
		t.Fatal(err)
	}

	origT := time.Date(2026, 11, 30, 22, 0, 0, 0, time.Local)
	adjT := origT.Add(8 * time.Hour) // crosses into 2026/12/01 06:00:00!
	items := []SourceItem{
		{
			ID: fp, OrigName: "trip.jpg", OrigExt: ".jpg",
			LocalPath: fp, Size: 4, CaptureTime: adjT, OrigCaptureTime: origT, TimeAdjusted: true,
		},
	}
	cfg := Config{
		TargetDir:     dstDir,
		Format:        FormatDateTimeSeq,
		Action:        ActionCopy,
		WriteEXIFTime: true,
	}
	plan, _ := BuildPlan(items, cfg)
	if len(plan) != 1 || plan[0].DestRelPath != "2026/12/20261201060000001.jpg" {
		t.Fatalf("expected shifted Dec destination path, got %+v", plan)
	}
	done, post, err := Execute(context.Background(), plan, cfg, nil)
	if err != nil || post.Completed != 1 {
		t.Fatalf("execute failed: err=%v post=%+v", err, post)
	}
	info, err := os.Stat(done[0].DestFullPath)
	if err != nil || info.Size() <= 4 {
		t.Fatalf("expected EXIF APP1 written into archived JPEG, err=%v size=%d", err, info.Size())
	}
}

func TestIncrementalArchiveIndexAndWebDAVExecuteAndHEICPlan(t *testing.T) {
	// 1. Local Execute writes .lumio-index.json and repeat BuildPlan uses it for instant dedup.
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	tShot := time.Date(2026, 10, 15, 11, 20, 30, 0, time.Local)
	p1 := filepath.Join(srcDir, "IMG_20261015_112030.jpg")
	writeDummyFile(t, p1, "indexed-photo-payload", tShot)

	items, err := ScanLocalPaths(context.Background(), []string{srcDir}, dstDir, nil)
	if err != nil || len(items) != 1 {
		t.Fatalf("scan failed: err=%v len=%d", err, len(items))
	}
	cfg := Config{TargetDir: dstDir, Format: FormatDateTimeSeq, Action: ActionCopy, SkipDuplicates: true}
	plan, _ := BuildPlan(items, cfg)
	_, post, err := Execute(context.Background(), plan, cfg, nil)
	if err != nil || post.Completed != 1 {
		t.Fatalf("execute failed: err=%v post=%+v", err, post)
	}
	idx := index.Load(dstDir)
	if idx.Count() != 1 {
		t.Fatalf("expected .lumio-index.json to contain 1 entry after execute, got %d", idx.Count())
	}
	// Repeat plan must immediately detect duplicate!
	plan2, sum2 := BuildPlan(items, cfg)
	if sum2.Duplicates != 1 || plan2[0].Status != StatusDuplicate {
		t.Fatalf("expected repeat BuildPlan to mark duplicate, got %+v", plan2)
	}

	// 2. HEIC -> JPG conversion mode previews .jpg destination extension in BuildPlan.
	heicPath := filepath.Join(srcDir, "IMG_LIVE.HEIC")
	writeDummyFile(t, heicPath, "heic-bytes", tShot)
	heicCfg := Config{
		TargetDir:        dstDir,
		Format:           FormatDateTimeSeq,
		ConvertHEICToJPG: true,
		HEICQuality:      90,
	}
	heicPlan, _ := BuildPlan([]SourceItem{
		{ID: heicPath, OrigName: "IMG_LIVE.HEIC", OrigExt: ".heic", LocalPath: heicPath, Size: 10, CaptureTime: tShot},
	}, heicCfg)
	if len(heicPlan) != 1 || filepath.Ext(heicPlan[0].DestName) != ".jpg" {
		t.Fatalf("expected .jpg planned destination when ConvertHEICToJPG=true, got %+v", heicPlan)
	}

	// 3. WebDAV Execute uploads via MKCOL + PUT and skips on repeat HEAD size match.
	var mu sync.Mutex
	uploaded := map[string][]byte{}
	davSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case http.MethodHead:
			b, ok := uploaded[r.URL.Path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			uploaded[r.URL.Path] = b
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer davSrv.Close()

	davCfg := Config{
		Format:         FormatDateTimeSeq,
		SkipDuplicates: true,
		WebDAV: storage.WebDAVConfig{
			Enabled: true,
			BaseURL: davSrv.URL,
			SubPath: "Archive",
		},
	}
	davPlan, _ := BuildPlan(items, davCfg)
	_, davPost, err := Execute(context.Background(), davPlan, davCfg, nil)
	if err != nil || davPost.Completed != 1 {
		t.Fatalf("WebDAV execute failed: err=%v post=%+v", err, davPost)
	}
	// Second run must skip duplicate via HEAD!
	davPlan2, _ := BuildPlan(items, davCfg)
	_, davPost2, err := Execute(context.Background(), davPlan2, davCfg, nil)
	if err != nil || davPost2.Duplicates != 1 || davPost2.Completed != 0 {
		t.Fatalf("expected WebDAV second run to skip duplicate, err=%v post=%+v", err, davPost2)
	}
}
