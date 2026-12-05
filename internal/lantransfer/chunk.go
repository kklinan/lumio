package lantransfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/locales"
)

const (
	// QuickHashWindow is the head/tail byte window used for fast pre-upload deduplication.
	QuickHashWindow int64 = 64 * 1024
)

// QuickFileHash computes a fast SHA-256 fingerprint over the first 64 KB + last 64 KB
// (or the entire file when size <= 128 KB). Matches the mobile browser's preflight fingerprint.
func QuickFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := info.Size()
	h := sha256.New()
	if size <= QuickHashWindow*2 {
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	buf := make([]byte, QuickHashWindow)
	if _, err := io.ReadFull(f, buf); err != nil {
		return "", err
	}
	h.Write(buf)
	if _, err := f.ReadAt(buf, size-QuickHashWindow); err != nil {
		return "", err
	}
	h.Write(buf)
	return hex.EncodeToString(h.Sum(nil)), nil
}

type byteRange struct {
	start int64
	end   int64 // exclusive
}

type chunkSession struct {
	mu           sync.Mutex
	id           string
	baseName     string
	batchID      string
	totalSize    int64
	fallbackTime time.Time
	partPath     string
	ranges       []byteRange
}

func (cs *chunkSession) addRange(start, end int64) {
	if end <= start {
		return
	}
	cs.ranges = append(cs.ranges, byteRange{start: start, end: end})
	slices.SortFunc(cs.ranges, func(a, b byteRange) int {
		if a.start != b.start {
			if a.start < b.start {
				return -1
			}
			return 1
		}
		if a.end < b.end {
			return -1
		}
		if a.end > b.end {
			return 1
		}
		return 0
	})
	merged := cs.ranges[:0]
	for _, r := range cs.ranges {
		if len(merged) == 0 || r.start > merged[len(merged)-1].end {
			merged = append(merged, r)
		} else if r.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = r.end
		}
	}
	cs.ranges = merged
}

func (cs *chunkSession) isComplete() bool {
	return len(cs.ranges) == 1 && cs.ranges[0].start == 0 && cs.ranges[0].end == cs.totalSize
}

func (s *Server) markSeenHash(size int64, hash string) {
	if size <= 0 || hash == "" {
		return
	}
	s.mu.Lock()
	if s.seenHashes == nil {
		s.seenHashes = map[string]bool{}
	}
	s.seenHashes[fmt.Sprintf("%d:%s", size, strings.ToLower(hash))] = true
	s.mu.Unlock()
}

func (s *Server) isSeenHash(size int64, hash string) bool {
	if size <= 0 || hash == "" {
		return false
	}
	s.mu.Lock()
	ok := s.seenHashes != nil && s.seenHashes[fmt.Sprintf("%d:%s", size, strings.ToLower(hash))]
	s.mu.Unlock()
	return ok
}

// SetDuplicateChecker registers a callback invoked by /preflight to detect whether a file
// with the given (name, size, quickHash) already exists in the desktop plan or TargetDir.
func (s *Server) SetDuplicateChecker(fn func(name string, size int64, quickHash string) bool) {
	s.mu.Lock()
	s.dupChecker = fn
	s.mu.Unlock()
}

type preflightRequest struct {
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	LastModified int64  `json:"lastModified"`
	HeadHash     string `json:"headHash"`
}

func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var req preflightRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	baseName := sanitizeFileName(filepath.Base(strings.TrimSpace(req.Name)))
	if baseName == "" || req.Size <= 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "exists": false})
		return
	}
	if metadata.ClassifyExtension(baseName) == metadata.MediaUnknown {
		lang, _ := resolveRequestLang(r)
		m := locales.In(lang)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"exists":      false,
			"unsupported": true,
			"error":       m.MobileErrUnsupported(baseName),
		})
		return
	}

	hash := strings.ToLower(strings.TrimSpace(req.HeadHash))
	exists := s.isSeenHash(req.Size, hash)
	if !exists {
		s.mu.Lock()
		checker := s.dupChecker
		s.mu.Unlock()
		if checker != nil && hash != "" {
			exists = checker(baseName, req.Size, hash)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":     true,
		"exists": exists,
	})
}

func sanitizeUploadID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() >= 64 {
			break
		}
	}
	return b.String()
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	lang, _ := resolveRequestLang(r)
	m := locales.In(lang)

	uploadID := sanitizeUploadID(r.URL.Query().Get("uploadId"))
	if uploadID == "" {
		http.Error(w, "missing uploadId", http.StatusBadRequest)
		return
	}
	rawName := strings.TrimSpace(r.URL.Query().Get("name"))
	baseName := sanitizeFileName(filepath.Base(rawName))
	if baseName == "" {
		http.Error(w, m.MobileErrMissingName(), http.StatusBadRequest)
		return
	}
	if metadata.ClassifyExtension(baseName) == metadata.MediaUnknown {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnsupportedMediaType)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": m.MobileErrUnsupported(baseName)})
		return
	}

	totalSize, err1 := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	offset, err2 := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err1 != nil || err2 != nil || totalSize <= 0 || offset < 0 || offset >= totalSize {
		http.Error(w, "invalid chunk offset or total size", http.StatusBadRequest)
		return
	}

	batchID := sanitizeFileName(r.URL.Query().Get("batch"))
	if batchID == "" {
		batchID = "mobile"
	}
	var fallbackTime time.Time
	if msStr := r.URL.Query().Get("lastModified"); msStr != "" {
		if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil && ms > 0 {
			fallbackTime = time.UnixMilli(ms).In(time.Local)
		}
	}

	// Obtain or create chunk session.
	s.mu.Lock()
	if s.chunks == nil {
		s.chunks = map[string]*chunkSession{}
	}
	cs, ok := s.chunks[uploadID]
	if !ok {
		chunkDir := filepath.Join(s.stageDir, ".chunks")
		_ = os.MkdirAll(chunkDir, 0o755)
		cs = &chunkSession{
			id:           uploadID,
			baseName:     baseName,
			batchID:      batchID,
			totalSize:    totalSize,
			fallbackTime: fallbackTime,
			partPath:     filepath.Join(chunkDir, uploadID+".part"),
		}
		s.chunks[uploadID] = cs
	}
	s.mu.Unlock()

	cs.mu.Lock()
	defer cs.mu.Unlock()

	if cs.totalSize != totalSize {
		http.Error(w, "chunk total size mismatch", http.StatusBadRequest)
		return
	}

	// Limit read to remaining bytes + 1 so oversized chunks are caught immediately.
	maxAllow := totalSize - offset
	chunkData, readErr := io.ReadAll(io.LimitReader(r.Body, maxAllow+1))
	if readErr != nil || len(chunkData) == 0 || int64(len(chunkData)) > maxAllow {
		http.Error(w, m.MobileErrInterrupted(), http.StatusBadRequest)
		return
	}

	f, err := os.OpenFile(cs.partPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	nWritten, writeErr := f.WriteAt(chunkData, offset)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil || nWritten != len(chunkData) {
		http.Error(w, m.MobileErrInterrupted(), http.StatusInternalServerError)
		return
	}

	cs.addRange(offset, offset+int64(nWritten))
	isFinal := r.URL.Query().Get("final") == "1" || r.URL.Query().Get("final") == "true"

	if !isFinal {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"offset":   offset,
			"received": nWritten,
		})
		return
	}

	// Finalize: verify full coverage [0, totalSize) and exact disk size.
	info, statErr := os.Stat(cs.partPath)
	if !cs.isComplete() || statErr != nil || info.Size() != totalSize {
		http.Error(w, "incomplete chunked upload", http.StatusBadRequest)
		return
	}

	seq := s.received.Add(1)
	slotDir := filepath.Join(s.stageDir, fmt.Sprintf("%05d", seq))
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	finalPath := filepath.Join(slotDir, cs.baseName)
	if err := os.Rename(cs.partPath, finalPath); err != nil {
		_ = os.RemoveAll(slotDir)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	delete(s.chunks, uploadID)
	s.mu.Unlock()

	resp, err := s.finalizeUploadedFile(seq, finalPath, cs.baseName, cs.batchID, totalSize, cs.fallbackTime)
	if err != nil {
		_ = os.RemoveAll(slotDir)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) finalizeUploadedFile(
	seq int64,
	localPath, baseName, batchID string,
	written int64,
	fallbackTime time.Time,
) (map[string]any, error) {
	if !fallbackTime.IsZero() {
		_ = os.Chtimes(localPath, fallbackTime, fallbackTime)
	}
	metaRes, err := metadata.ExtractFromFile(localPath, baseName, fallbackTime)
	if err != nil {
		return nil, err
	}
	if qh, err := QuickFileHash(localPath); err == nil {
		s.markSeenHash(written, qh)
	}

	s.bytesRecv.Add(written)
	item := organizer.SourceItem{
		ID:                fmt.Sprintf("lan:%d:%s", seq, baseName),
		OrigName:          baseName,
		OrigExt:           strings.ToLower(filepath.Ext(baseName)),
		SourceGroup:       "lan:" + batchID,
		LocalPath:         localPath,
		DisplaySource:     locales.MobileSourcePrefix(baseName),
		Size:              written,
		Kind:              metaRes.Kind,
		CaptureTime:       metaRes.CaptureTime,
		TimeSource:        metaRes.Source,
		CameraMake:        metaRes.CameraMake,
		CameraModel:       metaRes.CameraModel,
		CameraLabel:       metadata.FormatCameraName(metaRes.CameraMake, metaRes.CameraModel),
		MotionPhoto:       metaRes.MotionPhoto,
		MotionVideoOffset: metaRes.MotionVideoOffset,
		IsScreenshot:      metaRes.IsScreenshot,
		ReadOnlySrc:       true,
		DeleteStaged:      true,
	}

	if s.onItem != nil {
		s.onItem(item)
	}

	return map[string]any{
		"ok":          true,
		"name":        baseName,
		"size":        written,
		"captureTime": metaRes.CaptureTime.Format("2006-01-02 15:04:05"),
	}, nil
}
