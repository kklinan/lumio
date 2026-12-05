package organizer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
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
