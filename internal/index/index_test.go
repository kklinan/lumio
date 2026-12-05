package index

import (
	"testing"
)

func TestArchiveIndexLoadRecordSaveRemove(t *testing.T) {
	dir := t.TempDir()
	idx := Load(dir)
	if idx.Count() != 0 {
		t.Fatalf("expected empty index, got %d", idx.Count())
	}

	idx.Record("2026/11/20261126094101001.jpg", 12345, 1795657261, "abc123hash")
	if err := idx.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded := Load(dir)
	if reloaded.Count() != 1 {
		t.Fatalf("expected 1 entry after reload, got %d", reloaded.Count())
	}
	h, ok := reloaded.LookupHash("2026/11/20261126094101001.jpg", 12345, 1795657261)
	if !ok || h != "abc123hash" {
		t.Fatalf("LookupHash mismatch: ok=%v h=%q", ok, h)
	}
	// Mismatched mtime invalidates cache hit
	if _, ok := reloaded.LookupHash("2026/11/20261126094101001.jpg", 12345, 999); ok {
		t.Fatalf("expected cache miss on changed mtime")
	}
	if !reloaded.HasHash(12345, "abc123hash") {
		t.Fatalf("expected HasHash true")
	}

	reloaded.Remove("2026/11/20261126094101001.jpg")
	if err := reloaded.Save(); err != nil {
		t.Fatal(err)
	}
	afterRemove := Load(dir)
	if afterRemove.Count() != 0 {
		t.Fatalf("expected 0 entries after remove, got %d", afterRemove.Count())
	}
}
