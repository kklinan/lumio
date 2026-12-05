package organizer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"lumio/internal/metadata"
	"lumio/locales"
)

// FormatSample returns an example filename stem for the given format and timestamp.
func FormatSample(format NameFormat, t time.Time, seq int) string {
	return formatPrefix(format, t) + formatSeq(seq)
}

func formatPrefix(format NameFormat, t time.Time) string {
	if format == FormatDateSeq {
		return t.Format("20060102")
	}
	return t.Format("20060102150405")
}

func formatSeq(seq int) string {
	if seq < 1 {
		seq = 1
	}
	if seq <= 999 {
		return fmt.Sprintf("%03d", seq)
	}
	return strconv.Itoa(seq)
}

// ScanLocalPaths scans files and directories recursively for supported photos and videos.
func ScanLocalPaths(ctx context.Context, paths []string, excludeDir string, onProgress func(ProgressEvent)) ([]SourceItem, error) {
	var excludeClean string
	if strings.TrimSpace(excludeDir) != "" {
		if abs, err := filepath.Abs(excludeDir); err == nil {
			excludeClean = filepath.Clean(abs)
		}
	}

	seenPaths := map[string]bool{}
	var rawFiles []string

	for _, root := range paths {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		absRoot = filepath.Clean(absRoot)
		info, err := os.Stat(absRoot)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if metadata.ClassifyExtension(absRoot) != metadata.MediaUnknown && !seenPaths[absRoot] {
				seenPaths[absRoot] = true
				rawFiles = append(rawFiles, absRoot)
			}
			continue
		}

		_ = filepath.WalkDir(absRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return nil // skip unreadable subdirectories
			}
			cleanP := filepath.Clean(p)
			if d.IsDir() {
				if cleanP != absRoot && shouldSkipDir(d.Name(), cleanP, excludeClean) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "~$") {
				return nil
			}
			if metadata.ClassifyExtension(d.Name()) == metadata.MediaUnknown {
				return nil
			}
			if !seenPaths[cleanP] {
				seenPaths[cleanP] = true
				rawFiles = append(rawFiles, cleanP)
			}
			return nil
		})
	}

	items := make([]SourceItem, 0, len(rawFiles))
	total := len(rawFiles)
	for i, fp := range rawFiles {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		info, err := os.Stat(fp)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		metaRes, err := metadata.ExtractFromFile(fp, filepath.Base(fp), time.Time{})
		if err != nil {
			continue
		}
		ext := strings.ToLower(filepath.Ext(fp))
		items = append(items, SourceItem{
			ID:            fp,
			OrigName:      filepath.Base(fp),
			OrigExt:       ext,
			SourceGroup:   filepath.Dir(fp),
			LocalPath:     fp,
			DisplaySource: fp,
			Size:          info.Size(),
			Kind:          metaRes.Kind,
			CaptureTime:   metaRes.CaptureTime,
			TimeSource:    metaRes.Source,
		})
		if onProgress != nil && (i%15 == 0 || i == total-1) {
			onProgress(ProgressEvent{
				Phase:       locales.ProgressScanMetadata(),
				Current:     i + 1,
				Total:       total,
				CurrentFile: filepath.Base(fp),
			})
		}
	}
	return items, nil
}

func shouldSkipDir(name, fullPath, excludeClean string) bool {
	if excludeClean != "" && strings.EqualFold(fullPath, excludeClean) {
		return true
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, ".") {
		return true
	}
	switch lower {
	case "$recycle.bin", "system volume information", "thumbnails", ".thumbnails", "__macosx", "node_modules":
		return true
	}
	return false
}

type mediaGroup struct {
	primary    SourceItem
	companion  *SourceItem // optional Live Photo .mov companion
	captureKey time.Time
}

type targetMonthIndex struct {
	existingNames map[string]bool     // lowercase filename -> exists
	maxSeqByPref  map[string]int      // prefix -> highest existing sequence number
	bySize        map[int64][]*diskEntry
}

type diskEntry struct {
	path string
	hash string // computed lazily only on size collision
}

// BuildPlan sorts items by capture time, pairs Apple Live Photos if requested,
// checks target directories for duplicates & existing sequence numbers, and computes destination paths.
func BuildPlan(items []SourceItem, cfg Config) ([]PlanItem, Summary) {
	var summary Summary
	if len(items) == 0 {
		return nil, summary
	}
	if cfg.Format != FormatDateSeq && cfg.Format != FormatDateTimeSeq {
		cfg.Format = FormatDateTimeSeq
	}

	groups := groupLivePhotos(items, cfg.PairLivePhotos)

	// Sort all groups chronologically by CaptureTime (with deterministic tie-breakers).
	slices.SortFunc(groups, func(a, b mediaGroup) int {
		if !a.captureKey.Equal(b.captureKey) {
			if a.captureKey.Before(b.captureKey) {
				return -1
			}
			return 1
		}
		c := strings.Compare(strings.ToLower(a.primary.OrigName), strings.ToLower(b.primary.OrigName))
		if c != 0 {
			return c
		}
		return strings.Compare(a.primary.ID, b.primary.ID)
	})

	targetClean := strings.TrimSpace(cfg.TargetDir)
	monthCaches := map[string]*targetMonthIndex{}
	getMonthIdx := func(yearStr, monthStr string) *targetMonthIndex {
		key := yearStr + "/" + monthStr
		if idx, ok := monthCaches[key]; ok {
			return idx
		}
		idx := scanTargetMonth(targetClean, yearStr, monthStr, cfg.Format)
		monthCaches[key] = idx
		return idx
	}

	// Track batch-level content hashes (by size -> hash set) to deduplicate within the same import batch too.
	batchBySize := map[int64][]diskEntry{}
	seqCounters := map[string]int{} // monthKey + ":" + prefix -> last assigned seq

	plan := make([]PlanItem, 0, len(items))
	yearMonthSeen := map[string]bool{}

	for _, g := range groups {
		t := g.primary.CaptureTime.In(time.Local)
		yearStr := t.Format("2006")
		monthStr := t.Format("01")
		ymKey := yearStr + "/" + monthStr
		yearMonthSeen[ymKey] = true

		mIdx := getMonthIdx(yearStr, monthStr)

		// Check duplicate for primary (and companion if present)
		primDup := cfg.SkipDuplicates && isDuplicateFile(g.primary.LocalPath, g.primary.Size, mIdx, batchBySize)
		compDup := false
		if g.companion != nil {
			compDup = cfg.SkipDuplicates && isDuplicateFile(g.companion.LocalPath, g.companion.Size, mIdx, batchBySize)
		}

		prefix := formatPrefix(cfg.Format, t)
		counterKey := ymKey + ":" + prefix
		seq := seqCounters[counterKey]
		if existingMax := mIdx.maxSeqByPref[prefix]; existingMax > seq {
			seq = existingMax
		}

		// Allocate next available sequence number if at least one file in this group needs writing.
		var chosenStem string
		if !primDup || (g.companion != nil && !compDup) {
			for {
				seq++
				stem := prefix + formatSeq(seq)
				primName := strings.ToLower(stem + normalizeExt(g.primary.OrigExt))
				if !primDup && mIdx.existingNames[primName] {
					continue
				}
				if g.companion != nil && !compDup {
					compName := strings.ToLower(stem + normalizeExt(g.companion.OrigExt))
					if mIdx.existingNames[compName] || compName == primName {
						continue
					}
				}
				chosenStem = stem
				break
			}
			seqCounters[counterKey] = seq
		} else {
			chosenStem = prefix + formatSeq(max(seq, 1))
		}

		// Emit primary PlanItem
		primExt := normalizeExt(g.primary.OrigExt)
		primDestName := chosenStem + primExt
		primItem := makePlanItem(g.primary, cfg.TargetDir, yearStr, monthStr, primDestName, g.companion != nil, primDup)
		if !primDup {
			mIdx.existingNames[strings.ToLower(primDestName)] = true
			recordBatchFile(g.primary.LocalPath, g.primary.Size, batchBySize)
		}
		plan = append(plan, primItem)
		accumulateSummary(&summary, primItem)

		// Emit companion Live Photo video PlanItem
		if g.companion != nil {
			summary.LivePairs++
			compExt := normalizeExt(g.companion.OrigExt)
			compDestName := chosenStem + compExt
			compItem := makePlanItem(*g.companion, cfg.TargetDir, yearStr, monthStr, compDestName, true, compDup)
			if !compDup {
				mIdx.existingNames[strings.ToLower(compDestName)] = true
				recordBatchFile(g.companion.LocalPath, g.companion.Size, batchBySize)
			}
			plan = append(plan, compItem)
			accumulateSummary(&summary, compItem)
		}
	}

	summary.YearMonths = len(yearMonthSeen)
	return plan, summary
}

func makePlanItem(src SourceItem, targetDir, yearStr, monthStr, destName string, paired, isDup bool) PlanItem {
	relPath := filepath.Join(yearStr, monthStr, destName)
	var fullPath string
	if strings.TrimSpace(targetDir) != "" {
		fullPath = filepath.Join(targetDir, relPath)
	} else {
		fullPath = relPath
	}
	status := StatusPending
	if isDup {
		status = StatusDuplicate
	}
	return PlanItem{
		Source:       src,
		YearDir:      yearStr,
		MonthDir:     monthStr,
		DestName:     destName,
		DestRelPath:  filepath.ToSlash(relPath),
		DestFullPath: fullPath,
		PairedLive:   paired,
		Status:       status,
	}
}

func accumulateSummary(s *Summary, item PlanItem) {
	s.Total++
	s.TotalBytes += item.Source.Size
	if item.Source.Kind == metadata.MediaVideo {
		s.Videos++
	} else {
		s.Photos++
	}
	if item.Status == StatusDuplicate {
		s.Duplicates++
	} else {
		s.Planned++
	}
}

func groupLivePhotos(items []SourceItem, enable bool) []mediaGroup {
	if !enable {
		groups := make([]mediaGroup, len(items))
		for i, it := range items {
			groups[i] = mediaGroup{primary: it, captureKey: it.CaptureTime}
		}
		return groups
	}

	// Index candidate photos by (sourceGroup, lowerStem)
	type key struct {
		dir  string
		stem string
	}
	photoIdx := map[key]int{}
	groups := make([]mediaGroup, 0, len(items))
	pairedVideoIDs := map[string]bool{}

	// First pass: collect photos that can anchor a Live Photo pair (.heic, .heif, .jpg, .jpeg)
	for _, it := range items {
		if it.Kind != metadata.MediaPhoto {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(it.OrigName, filepath.Ext(it.OrigName)))
		k := key{dir: strings.ToLower(it.SourceGroup), stem: stem}
		gIdx := len(groups)
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
		if _, exists := photoIdx[k]; !exists {
			photoIdx[k] = gIdx
		}
	}

	// Second pass: match .mov companions (<= 80 MB) with matching stem in same directory
	for _, it := range items {
		if it.Kind != metadata.MediaVideo {
			continue
		}
		if it.OrigExt == ".mov" && it.Size <= 80*1024*1024 {
			stem := strings.ToLower(strings.TrimSuffix(it.OrigName, filepath.Ext(it.OrigName)))
			k := key{dir: strings.ToLower(it.SourceGroup), stem: stem}
			if gIdx, ok := photoIdx[k]; ok && groups[gIdx].companion == nil {
				diff := groups[gIdx].primary.CaptureTime.Sub(it.CaptureTime).Abs()
				// Allow match if within 2 minutes or if video fell back to non-EXIF timestamp
				if diff <= 2*time.Minute || !strings.Contains(it.TimeSource, "QuickTime") {
					compCopy := it
					groups[gIdx].companion = &compCopy
					pairedVideoIDs[it.ID] = true
					continue
				}
			}
		}
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
	}

	_ = pairedVideoIDs
	return groups
}

func scanTargetMonth(targetDir, yearStr, monthStr string, format NameFormat) *targetMonthIndex {
	idx := &targetMonthIndex{
		existingNames: map[string]bool{},
		maxSeqByPref:  map[string]int{},
		bySize:        map[int64][]*diskEntry{},
	}
	if targetDir == "" {
		return idx
	}
	monthPath := filepath.Join(targetDir, yearStr, monthStr)
	entries, err := os.ReadDir(monthPath)
	if err != nil {
		return idx
	}

	prefixLen := 14
	if format == FormatDateSeq {
		prefixLen = 8
	}

	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		lowerName := strings.ToLower(e.Name())
		idx.existingNames[lowerName] = true

		info, err := e.Info()
		if err == nil && info.Size() > 0 {
			full := filepath.Join(monthPath, e.Name())
			idx.bySize[info.Size()] = append(idx.bySize[info.Size()], &diskEntry{path: full})
		}

		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		// For FormatDateSeq (8-digit date), avoid treating 17-digit YYYYMMDDHHmmss001 stems as 9-digit sequence numbers.
		if len(stem) > prefixLen && (format != FormatDateSeq || len(stem) <= 13) {
			pref := stem[:prefixLen]
			seqPart := stem[prefixLen:]
			if isAllDigits(pref) && isAllDigits(seqPart) {
				if n, err := strconv.Atoi(seqPart); err == nil && n > idx.maxSeqByPref[pref] {
					idx.maxSeqByPref[pref] = n
				}
			}
		}
	}
	return idx
}

func isDuplicateFile(srcPath string, srcSize int64, mIdx *targetMonthIndex, batchBySize map[int64][]diskEntry) bool {
	if srcPath == "" || srcSize <= 0 {
		return false
	}
	diskCandidates := mIdx.bySize[srcSize]
	batchCandidates := batchBySize[srcSize]
	if len(diskCandidates) == 0 && len(batchCandidates) == 0 {
		return false
	}

	srcHash, err := hashFile(srcPath)
	if err != nil {
		return false
	}

	for _, dc := range diskCandidates {
		if dc.path == srcPath {
			return true
		}
		if dc.hash == "" {
			if h, err := hashFile(dc.path); err == nil {
				dc.hash = h
			} else {
				dc.hash = "err"
			}
		}
		if dc.hash == srcHash {
			return true
		}
	}

	for i := range batchCandidates {
		if batchCandidates[i].path == srcPath {
			continue
		}
		if batchCandidates[i].hash == "" {
			if h, err := hashFile(batchCandidates[i].path); err == nil {
				batchCandidates[i].hash = h
			} else {
				batchCandidates[i].hash = "err"
			}
		}
		if batchCandidates[i].hash == srcHash {
			return true
		}
	}
	return false
}

func recordBatchFile(srcPath string, srcSize int64, batchBySize map[int64][]diskEntry) {
	if srcPath == "" || srcSize <= 0 {
		return
	}
	batchBySize[srcSize] = append(batchBySize[srcSize], diskEntry{path: srcPath})
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Execute runs the planned copy or move operations into TargetDir/YYYY/MM/.
func Execute(ctx context.Context, plan []PlanItem, cfg Config, onProgress func(ProgressEvent)) ([]PlanItem, Summary, error) {
	start := time.Now()
	if strings.TrimSpace(cfg.TargetDir) == "" {
		return plan, Summary{}, errors.New(locales.ErrNoTargetDir())
	}

	out := slices.Clone(plan)
	var bytesTotal int64
	actionable := 0
	for _, it := range out {
		if it.Status == StatusPending {
			actionable++
			bytesTotal += it.Source.Size
		}
	}

	var bytesDone int64
	doneCount := 0

	for i := range out {
		if ctx.Err() != nil {
			return out, computePostSummary(out, time.Since(start)), ctx.Err()
		}
		item := &out[i]
		if item.Status == StatusDuplicate {
			if item.Source.DeleteStaged && item.Source.LocalPath != "" {
				_ = os.Remove(item.Source.LocalPath)
			}
			continue
		}
		if item.Status != StatusPending {
			continue
		}

		doneCount++
		if onProgress != nil {
			onProgress(ProgressEvent{
				Phase:       locales.ProgressWritingFiles(),
				Current:     doneCount,
				Total:       actionable,
				CurrentFile: fmt.Sprintf("%s -> %s", item.Source.OrigName, item.DestRelPath),
				BytesDone:   bytesDone,
				BytesTotal:  bytesTotal,
			})
		}

		destDir := filepath.Dir(item.DestFullPath)
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			item.Status = StatusFailed
			item.ErrorMsg = err.Error()
			continue
		}

		// Guard against overwriting if another file appeared concurrently.
		finalDest := ensureUniquePath(item.DestFullPath)
		if finalDest != item.DestFullPath {
			item.DestFullPath = finalDest
			item.DestName = filepath.Base(finalDest)
			item.DestRelPath = filepath.ToSlash(filepath.Join(item.YearDir, item.MonthDir, item.DestName))
		}

		shouldMove := (cfg.Action == ActionMove && !item.Source.ReadOnlySrc) || item.Source.DeleteStaged
		var err error
		if shouldMove {
			err = moveFileSafe(item.Source.LocalPath, item.DestFullPath, item.Source.CaptureTime)
		} else {
			err = copyFileAtomic(ctx, item.Source.LocalPath, item.DestFullPath, item.Source.CaptureTime)
		}

		if err != nil {
			item.Status = StatusFailed
			item.ErrorMsg = err.Error()
			if item.Source.DeleteStaged && item.Source.LocalPath != "" {
				_ = os.Remove(item.Source.LocalPath)
			}
			continue
		}

		item.Status = StatusDone
		bytesDone += item.Source.Size
	}

	if onProgress != nil {
		onProgress(ProgressEvent{
			Phase:      locales.ProgressDone(),
			Current:    actionable,
			Total:      actionable,
			BytesDone:  bytesDone,
			BytesTotal: bytesTotal,
		})
	}

	return out, computePostSummary(out, time.Since(start)), nil
}

func computePostSummary(plan []PlanItem, elapsed time.Duration) Summary {
	var s Summary
	ym := map[string]bool{}
	for _, it := range plan {
		s.Total++
		s.TotalBytes += it.Source.Size
		if it.Source.Kind == metadata.MediaVideo {
			s.Videos++
		} else {
			s.Photos++
		}
		ym[it.YearDir+"/"+it.MonthDir] = true
		switch it.Status {
		case StatusDone:
			s.Completed++
			s.Planned++
		case StatusDuplicate:
			s.Duplicates++
		case StatusFailed:
			s.Failed++
			s.Planned++
		case StatusPending:
			s.Planned++
		}
		if it.PairedLive && it.Source.Kind == metadata.MediaVideo {
			s.LivePairs++
		}
	}
	s.YearMonths = len(ym)
	s.Elapsed = elapsed
	return s
}

func copyFileAtomic(ctx context.Context, src, dst string, preserveTime time.Time) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	srcInfo, err := in.Stat()
	if err != nil {
		return err
	}

	tmpPath := fmt.Sprintf("%s.lumio-%d.tmp", dst, time.Now().UnixNano())
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}

	buf := make([]byte, 256*1024)
	var written int64
	copyErr := func() error {
		defer out.Close()
		for {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			nr, rerr := in.Read(buf)
			if nr > 0 {
				nw, werr := out.Write(buf[:nr])
				written += int64(nw)
				if werr != nil {
					return werr
				}
				if nw != nr {
					return io.ErrShortWrite
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
		}
		if written != srcInfo.Size() {
			return errors.New(locales.ErrSizeMismatch(strconv.FormatInt(written, 10), strconv.FormatInt(srcInfo.Size(), 10)))
		}
		return out.Sync()
	}()

	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return copyErr
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	if !preserveTime.IsZero() {
		_ = os.Chtimes(dst, preserveTime, preserveTime)
	}
	return nil
}

func moveFileSafe(src, dst string, preserveTime time.Time) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	// Fast path: same-volume rename.
	if err := os.Rename(src, dst); err == nil {
		if !preserveTime.IsZero() {
			_ = os.Chtimes(dst, preserveTime, preserveTime)
		}
		return nil
	}
	// Cross-volume fallback: atomic copy + verify + remove original.
	if err := copyFileAtomic(context.Background(), src, dst, preserveTime); err != nil {
		return err
	}
	return os.Remove(src)
}

func ensureUniquePath(dst string) string {
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	dir := filepath.Dir(dst)
	ext := filepath.Ext(dst)
	stem := strings.TrimSuffix(filepath.Base(dst), ext)
	for extra := 1; extra < 10000; extra++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, extra, ext))
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return dst
}

func normalizeExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ""
	}
	if !strings.HasPrefix(ext, ".") {
		return "." + ext
	}
	return ext
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
