package index

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const IndexFileName = ".lumio-index.json"

// Entry records one archived file's cached size, mtime, and SHA-256 fingerprint.
type Entry struct {
	RelPath     string `json:"relPath"`
	Size        int64  `json:"size"`
	ModTimeUnix int64  `json:"modTimeUnix"`
	SHA256      string `json:"sha256"`
}

type indexFile struct {
	Version int              `json:"version"`
	Updated int64            `json:"updated"`
	Entries map[string]Entry `json:"entries"` // normalized slash relPath -> Entry
}

// ArchiveIndex caches SHA-256 hashes of already-archived files inside a TargetDir so incremental
// imports do not re-hash unchanged files on disk.
type ArchiveIndex struct {
	mu      sync.RWMutex
	dir     string
	entries map[string]Entry
	dirty   bool
}

// Load opens <targetDir>/.lumio-index.json if present, or returns an empty in-memory index.
func Load(targetDir string) *ArchiveIndex {
	idx := &ArchiveIndex{
		dir:     targetDir,
		entries: make(map[string]Entry),
	}
	if targetDir == "" {
		return idx
	}
	p := filepath.Join(targetDir, IndexFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return idx
	}
	var f indexFile
	if err := json.Unmarshal(data, &f); err != nil || f.Entries == nil {
		return idx
	}
	idx.entries = f.Entries
	return idx
}

// LookupHash returns the cached SHA-256 for relPath when size and mtime still match.
func (idx *ArchiveIndex) LookupHash(relPath string, size, modTimeUnix int64) (string, bool) {
	if idx == nil || relPath == "" {
		return "", false
	}
	key := filepath.ToSlash(filepath.Clean(relPath))
	idx.mu.RLock()
	e, ok := idx.entries[key]
	idx.mu.RUnlock()
	if !ok || e.SHA256 == "" {
		return "", false
	}
	if e.Size != size || e.ModTimeUnix != modTimeUnix {
		return "", false
	}
	return e.SHA256, true
}

// HasHash reports whether any entry in the index matches both size and sha256.
func (idx *ArchiveIndex) HasHash(size int64, sha256 string) bool {
	if idx == nil || size <= 0 || sha256 == "" {
		return false
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	for _, e := range idx.entries {
		if e.Size == size && e.SHA256 == sha256 {
			return true
		}
	}
	return false
}

// Record stores or updates an archived file's fingerprint in the index.
func (idx *ArchiveIndex) Record(relPath string, size, modTimeUnix int64, sha256 string) {
	if idx == nil || relPath == "" || sha256 == "" {
		return
	}
	key := filepath.ToSlash(filepath.Clean(relPath))
	idx.mu.Lock()
	idx.entries[key] = Entry{
		RelPath:     key,
		Size:        size,
		ModTimeUnix: modTimeUnix,
		SHA256:      sha256,
	}
	idx.dirty = true
	idx.mu.Unlock()
}

// Remove deletes an entry from the index (e.g. after Undo removes an archived copy).
func (idx *ArchiveIndex) Remove(relPath string) {
	if idx == nil || relPath == "" {
		return
	}
	key := filepath.ToSlash(filepath.Clean(relPath))
	idx.mu.Lock()
	if _, ok := idx.entries[key]; ok {
		delete(idx.entries, key)
		idx.dirty = true
	}
	idx.mu.Unlock()
}

// Count returns the number of indexed files.
func (idx *ArchiveIndex) Count() int {
	if idx == nil {
		return 0
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.entries)
}

// Save atomically persists the index to <targetDir>/.lumio-index.json if modified.
func (idx *ArchiveIndex) Save() error {
	if idx == nil || idx.dir == "" {
		return nil
	}
	idx.mu.Lock()
	if !idx.dirty {
		idx.mu.Unlock()
		return nil
	}
	snap := make(map[string]Entry, len(idx.entries))
	for k, v := range idx.entries {
		snap[k] = v
	}
	idx.dirty = false
	dir := idx.dir
	idx.mu.Unlock()

	payload := indexFile{
		Version: 1,
		Updated: time.Now().Unix(),
		Entries: snap,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, IndexFileName)
	tmp := fmt.Sprintf("%s.%d.tmp", dst, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
