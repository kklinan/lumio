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

	"lumio/internal/converter"
	"lumio/internal/index"
	"lumio/internal/metadata"
	"lumio/internal/storage"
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

// ScanLocalPaths scans files and directories recursively for supported photos and videos
// using default filter settings (skipping macOS bundle packages).
func ScanLocalPaths(ctx context.Context, paths []string, excludeDir string, onProgress func(ProgressEvent)) ([]SourceItem, error) {
	return ScanLocalPathsWithFilter(ctx, paths, excludeDir, DefaultFilterConfig(), onProgress)
}

// ScanLocalPathsWithFilter scans files and directories recursively using the provided FilterConfig.
func ScanLocalPathsWithFilter(ctx context.Context, paths []string, excludeDir string, filter FilterConfig, onProgress func(ProgressEvent)) ([]SourceItem, error) {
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
				if cleanP != absRoot && shouldSkipDir(d.Name(), cleanP, excludeClean, filter.SkipMacOSBundles) {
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
			ID:                fp,
			OrigName:          filepath.Base(fp),
			OrigExt:           ext,
			SourceGroup:       filepath.Dir(fp),
			LocalPath:         fp,
			DisplaySource:     fp,
			Size:              info.Size(),
			Kind:              metaRes.Kind,
			CaptureTime:       metaRes.CaptureTime,
			TimeSource:        metaRes.Source,
			CameraMake:        metaRes.CameraMake,
			CameraModel:       metaRes.CameraModel,
			CameraLabel:       metadata.FormatCameraName(metaRes.CameraMake, metaRes.CameraModel),
			MotionPhoto:       metaRes.MotionPhoto,
			MotionVideoOffset: metaRes.MotionVideoOffset,
			IsScreenshot:      metaRes.IsScreenshot,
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

func shouldSkipDir(name, fullPath, excludeClean string, skipBundles bool) bool {
	if excludeClean != "" && strings.EqualFold(fullPath, excludeClean) {
		return true
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, ".") {
		return true
	}
	if skipBundles && isMacOSBundleDir(name) {
		return true
	}
	switch lower {
	case "$recycle.bin", "system volume information", "thumbnails", ".thumbnails", "__macosx", "node_modules":
		return true
	}
	return false
}

type pairedCompanion struct {
	item SourceItem
	kind string // "live", "raw_jpg", "sidecar"
}

type mediaGroup struct {
	primary    SourceItem
	companions []pairedCompanion // optional Live Photo .mov, RAW+JPG pair, and .xmp/.aae sidecars
	captureKey time.Time
}

type targetMonthIndex struct {
	existingNames map[string]bool     // lowercase filename -> exists
	maxSeqByPref  map[string]int      // prefix -> highest existing sequence number
	bySize        map[int64][]*diskEntry
}

type diskEntry struct {
	path        string
	relPath     string
	size        int64
	modTimeUnix int64
	hash        string // computed lazily only on size collision (cached via ArchiveIndex)
}

func plannedExt(src SourceItem, cfg Config) string {
	if cfg.ConvertHEICToJPG && converter.IsHEICExtension(src.OrigExt) {
		return ".jpg"
	}
	return normalizeExt(src.OrigExt)
}

// BuildPlan sorts items by capture time, applies active filters, pairs Apple Live Photos if requested,
// checks target directories for duplicates & existing sequence numbers, and computes destination paths.
func BuildPlan(items []SourceItem, cfg Config) ([]PlanItem, Summary) {
	var summary Summary
	filtered := FilterItems(items, cfg.Filter)
	if len(filtered) == 0 {
		return nil, summary
	}
	if cfg.Format != FormatDateSeq && cfg.Format != FormatDateTimeSeq && cfg.Format != FormatCustom {
		cfg.Format = FormatDateTimeSeq
	}
	if cfg.Format == FormatCustom {
		if ValidateTemplates(cfg.DirTemplate, cfg.NameTemplate) != nil {
			cfg.DirTemplate = DefaultDirTemplate
			cfg.NameTemplate = DefaultNameTemplate
		}
	}

	groups := groupLivePhotos(filtered, cfg.PairLivePhotos)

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
	var archIdx *index.ArchiveIndex
	if !cfg.WebDAV.Active() && targetClean != "" {
		archIdx = index.Load(targetClean)
	}
	dirCaches := map[string]*targetMonthIndex{}
	getDirIdx := func(relDir string) *targetMonthIndex {
		if idx, ok := dirCaches[relDir]; ok {
			return idx
		}
		if cfg.WebDAV.Active() {
			idx := &targetMonthIndex{
				existingNames: map[string]bool{},
				maxSeqByPref:  map[string]int{},
				bySize:        map[int64][]*diskEntry{},
			}
			dirCaches[relDir] = idx
			return idx
		}
		idx := scanTargetDir(targetClean, relDir, cfg.Format)
		dirCaches[relDir] = idx
		return idx
	}

	// Track batch-level content hashes (by size -> hash set) to deduplicate within the same import batch too.
	batchBySize := map[int64][]diskEntry{}
	seqCounters := map[string]int{} // relDir + ":" + prefixKey -> last assigned seq

	plan := make([]PlanItem, 0, len(filtered))
	targetDirsSeen := map[string]bool{}

	for _, g := range groups {
		t := g.primary.CaptureTime.In(time.Local)
		yearStr := t.Format("2006")
		monthStr := t.Format("01")
		relDir := renderRelativeDir(cfg, t, g.primary)
		targetDirsSeen[relDir] = true

		mIdx := getDirIdx(relDir)

		// Check duplicate for primary and all companions
		primDup := cfg.SkipDuplicates && isDuplicateFile(g.primary.LocalPath, g.primary.Size, mIdx, batchBySize, archIdx)
		compDups := make([]bool, len(g.companions))
		anyWrite := !primDup
		for ci, comp := range g.companions {
			dup := cfg.SkipDuplicates && isDuplicateFile(comp.item.LocalPath, comp.item.Size, mIdx, batchBySize, archIdx)
			compDups[ci] = dup
			if !dup {
				anyWrite = true
			}
		}

		prefixKey := renderStemCounterKey(cfg, t, g.primary)
		counterKey := relDir + ":" + prefixKey
		seq := seqCounters[counterKey]
		if cfg.Format != FormatCustom {
			if existingMax := mIdx.maxSeqByPref[prefixKey]; existingMax > seq {
				seq = existingMax
			}
		}

		// Allocate next available sequence number if at least one file in this group needs writing.
		var chosenStem string
		if anyWrite {
			for {
				seq++
				stem := renderCustomStem(cfg, t, g.primary, seq)
				usedInGroup := map[string]bool{}
				conflict := false

				primName := strings.ToLower(stem + plannedExt(g.primary, cfg))
				if !primDup {
					if mIdx.existingNames[primName] {
						conflict = true
					}
					usedInGroup[primName] = true
				}
				if !conflict {
					for ci, comp := range g.companions {
						if compDups[ci] {
							continue
						}
						compName := strings.ToLower(stem + plannedExt(comp.item, cfg))
						if mIdx.existingNames[compName] || usedInGroup[compName] {
							conflict = true
							break
						}
						usedInGroup[compName] = true
					}
				}
				if conflict {
					continue
				}
				chosenStem = stem
				break
			}
			seqCounters[counterKey] = seq
		} else {
			chosenStem = renderCustomStem(cfg, t, g.primary, max(seq, 1))
		}

		hasCompanions := len(g.companions) > 0
		primaryCompKind := ""
		for _, comp := range g.companions {
			if comp.kind == "live" {
				primaryCompKind = "live"
				break
			}
			if primaryCompKind == "" {
				primaryCompKind = comp.kind
			}
		}

		// Emit primary PlanItem
		primExt := plannedExt(g.primary, cfg)
		primDestName := chosenStem + primExt
		primItem := makePlanItem(g.primary, cfg.TargetDir, yearStr, monthStr, relDir, primDestName, hasCompanions, primaryCompKind, primDup)
		if !primDup {
			mIdx.existingNames[strings.ToLower(primDestName)] = true
			recordBatchFile(g.primary.LocalPath, g.primary.Size, batchBySize)
		}
		plan = append(plan, primItem)
		accumulateSummary(&summary, primItem)

		// Emit companion PlanItems (Live Photo .mov, RAW+JPG pair, .xmp/.aae sidecars)
		countedGroup := false
		for ci, comp := range g.companions {
			if !countedGroup {
				summary.LivePairs++
				countedGroup = true
			}
			compExt := plannedExt(comp.item, cfg)
			compDestName := chosenStem + compExt
			compItem := makePlanItem(comp.item, cfg.TargetDir, yearStr, monthStr, relDir, compDestName, true, comp.kind, compDups[ci])
			if !compDups[ci] {
				mIdx.existingNames[strings.ToLower(compDestName)] = true
				recordBatchFile(comp.item.LocalPath, comp.item.Size, batchBySize)
			}
			plan = append(plan, compItem)
			accumulateSummary(&summary, compItem)
		}
	}

	summary.YearMonths = len(targetDirsSeen)
	return plan, summary
}

func makePlanItem(src SourceItem, targetDir, yearStr, monthStr, destDirRel, destName string, paired bool, compKind string, isDup bool) PlanItem {
	relPath := filepath.Join(filepath.FromSlash(destDirRel), destName)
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
		Source:        src,
		YearDir:       yearStr,
		MonthDir:      monthStr,
		DestDirRel:    destDirRel,
		DestName:      destName,
		DestRelPath:   filepath.ToSlash(relPath),
		DestFullPath:  fullPath,
		PairedLive:    paired,
		CompanionKind: compKind,
		Status:        status,
	}
}

func accumulateSummary(s *Summary, item PlanItem) {
	s.Total++
	s.TotalBytes += item.Source.Size
	switch item.Source.Kind {
	case metadata.MediaVideo:
		s.Videos++
	case metadata.MediaPhoto:
		s.Photos++
	}
	if item.Status == StatusDuplicate {
		s.Duplicates++
	} else {
		s.Planned++
	}
}

func normalizeCompanionStem(origName string) string {
	lower := strings.ToLower(origName)
	ext := filepath.Ext(lower)
	stem := strings.TrimSuffix(lower, ext)
	// Support double-extension XMP sidecars such as DSC0001.ARW.xmp or IMG_0001.JPG.xmp
	if ext == ".xmp" || ext == ".aae" {
		if innerExt := filepath.Ext(stem); innerExt != "" && metadata.ClassifyExtension("x"+innerExt) != metadata.MediaUnknown {
			stem = strings.TrimSuffix(stem, innerExt)
		}
	}
	// Normalize Apple edited IMG_E1234 -> img_1234 so IMG_E1234.HEIC pairs with IMG_1234.AAE / IMG_1234.MOV.
	if strings.HasPrefix(stem, "img_e") && len(stem) > 5 && isAllDigits(stem[5:]) {
		stem = "img_" + stem[5:]
	}
	return stem
}

func groupLivePhotos(items []SourceItem, enable bool) []mediaGroup {
	if !enable {
		groups := make([]mediaGroup, len(items))
		for i, it := range items {
			groups[i] = mediaGroup{primary: it, captureKey: it.CaptureTime}
		}
		return groups
	}

	// Group by (sourceGroup, normalizedStem) supporting:
	// 1. Apple Live Photos (.heic/.jpg + .mov)
	// 2. Camera RAW + JPEG/HEIC pairs (e.g. DSC001.ARW + DSC001.JPG)
	// 3. Sidecar files (.xmp / .aae) attached to their parent photo or video
	type key struct {
		dir  string
		stem string
	}
	photoIdx := map[key]int{}
	videoIdx := map[key]int{}
	groups := make([]mediaGroup, 0, len(items))

	hasExtInGroup := func(g *mediaGroup, ext string) bool {
		if strings.EqualFold(g.primary.OrigExt, ext) {
			return true
		}
		for _, c := range g.companions {
			if strings.EqualFold(c.item.OrigExt, ext) {
				return true
			}
		}
		return false
	}

	// Pass 1: Collect RAW photos first as highest-priority anchors, then standard photos (pairing RAW+JPG when same stem).
	var rawPhotos, stdPhotos, videos, sidecars []SourceItem
	for _, it := range items {
		switch it.Kind {
		case metadata.MediaPhoto:
			if metadata.IsRAWExtension(it.OrigName) {
				rawPhotos = append(rawPhotos, it)
			} else {
				stdPhotos = append(stdPhotos, it)
			}
		case metadata.MediaVideo:
			videos = append(videos, it)
		case metadata.MediaSidecar:
			sidecars = append(sidecars, it)
		default:
			stdPhotos = append(stdPhotos, it)
		}
	}

	for _, it := range rawPhotos {
		k := key{dir: strings.ToLower(it.SourceGroup), stem: normalizeCompanionStem(it.OrigName)}
		gIdx := len(groups)
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
		if _, exists := photoIdx[k]; !exists {
			photoIdx[k] = gIdx
		}
	}

	for _, it := range stdPhotos {
		k := key{dir: strings.ToLower(it.SourceGroup), stem: normalizeCompanionStem(it.OrigName)}
		if gIdx, ok := photoIdx[k]; ok && metadata.IsRAWExtension(groups[gIdx].primary.OrigName) && !hasExtInGroup(&groups[gIdx], it.OrigExt) {
			groups[gIdx].companions = append(groups[gIdx].companions, pairedCompanion{item: it, kind: "raw_jpg"})
			continue
		}
		gIdx := len(groups)
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
		if _, exists := photoIdx[k]; !exists {
			photoIdx[k] = gIdx
		}
	}

	// Pass 2: Match Live Photo .mov companions (<= 80 MB) with matching stem in same directory.
	for _, it := range videos {
		k := key{dir: strings.ToLower(it.SourceGroup), stem: normalizeCompanionStem(it.OrigName)}
		if it.OrigExt == ".mov" && it.Size <= 80*1024*1024 {
			if gIdx, ok := photoIdx[k]; ok && !hasExtInGroup(&groups[gIdx], it.OrigExt) {
				diff := groups[gIdx].primary.CaptureTime.Sub(it.CaptureTime).Abs()
				if diff <= 2*time.Minute || !strings.Contains(it.TimeSource, "QuickTime") {
					groups[gIdx].companions = append(groups[gIdx].companions, pairedCompanion{item: it, kind: "live"})
					continue
				}
			}
		}
		gIdx := len(groups)
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
		if _, exists := videoIdx[k]; !exists {
			videoIdx[k] = gIdx
		}
	}

	// Pass 3: Attach .xmp / .aae sidecars to matching photo or video group; keep orphans standalone so nothing is lost.
	for _, it := range sidecars {
		k := key{dir: strings.ToLower(it.SourceGroup), stem: normalizeCompanionStem(it.OrigName)}
		if gIdx, ok := photoIdx[k]; ok && !hasExtInGroup(&groups[gIdx], it.OrigExt) {
			groups[gIdx].companions = append(groups[gIdx].companions, pairedCompanion{item: it, kind: "sidecar"})
			continue
		}
		if gIdx, ok := videoIdx[k]; ok && !hasExtInGroup(&groups[gIdx], it.OrigExt) {
			groups[gIdx].companions = append(groups[gIdx].companions, pairedCompanion{item: it, kind: "sidecar"})
			continue
		}
		groups = append(groups, mediaGroup{primary: it, captureKey: it.CaptureTime})
	}

	return groups
}

func scanTargetDir(targetDir, relDir string, format NameFormat) *targetMonthIndex {
	idx := &targetMonthIndex{
		existingNames: map[string]bool{},
		maxSeqByPref:  map[string]int{},
		bySize:        map[int64][]*diskEntry{},
	}
	if targetDir == "" {
		return idx
	}
	dirPath := filepath.Join(targetDir, filepath.FromSlash(relDir))
	entries, err := os.ReadDir(dirPath)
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
			full := filepath.Join(dirPath, e.Name())
			rel := filepath.ToSlash(filepath.Join(filepath.FromSlash(relDir), e.Name()))
			idx.bySize[info.Size()] = append(idx.bySize[info.Size()], &diskEntry{
				path:        full,
				relPath:     rel,
				size:        info.Size(),
				modTimeUnix: info.ModTime().Unix(),
			})
		}

		if format == FormatCustom {
			continue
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

func isDuplicateFile(srcPath string, srcSize int64, mIdx *targetMonthIndex, batchBySize map[int64][]diskEntry, archIdx *index.ArchiveIndex) bool {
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
			if cached, ok := archIdx.LookupHash(dc.relPath, dc.size, dc.modTimeUnix); ok {
				dc.hash = cached
			} else if h, err := hashFile(dc.path); err == nil {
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

// Execute runs the planned copy or move operations into TargetDir (or WebDAV when enabled).
func Execute(ctx context.Context, plan []PlanItem, cfg Config, onProgress func(ProgressEvent)) ([]PlanItem, Summary, error) {
	start := time.Now()
	useWebDAV := cfg.WebDAV.Active()
	if !useWebDAV && strings.TrimSpace(cfg.TargetDir) == "" {
		return plan, Summary{}, errors.New(locales.ErrNoTargetDir())
	}

	var davClient *storage.WebDAVClient
	var archIdx *index.ArchiveIndex
	if useWebDAV {
		var err error
		davClient, err = storage.NewWebDAVClient(cfg.WebDAV)
		if err != nil {
			return plan, Summary{}, err
		}
	} else {
		archIdx = index.Load(cfg.TargetDir)
		defer func() { _ = archIdx.Save() }()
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

		convertHEIC := cfg.ConvertHEICToJPG && converter.IsHEICExtension(item.Source.OrigExt)

		if useWebDAV {
			// Remote WebDAV target archiving
			if cfg.SkipDuplicates && !convertHEIC {
				if exists, remoteSize, err := davClient.Exists(ctx, item.DestRelPath); err == nil && exists && remoteSize == item.Source.Size {
					item.Status = StatusDuplicate
					if item.Source.DeleteStaged && item.Source.LocalPath != "" {
						_ = os.Remove(item.Source.LocalPath)
					}
					continue
				}
			}
			uploadPath := item.Source.LocalPath
			var tempConv string
			if convertHEIC {
				tempConv = filepath.Join(os.TempDir(), fmt.Sprintf("lumio-dav-%d.jpg", time.Now().UnixNano()))
				if err := converter.ConvertHEICToJPG(item.Source.LocalPath, tempConv, cfg.HEICQuality, item.Source.CaptureTime); err != nil {
					item.Status = StatusFailed
					item.ErrorMsg = err.Error()
					continue
				}
				uploadPath = tempConv
			}
			uploadErr := davClient.UploadFile(ctx, uploadPath, item.DestRelPath)
			if tempConv != "" {
				_ = os.Remove(tempConv)
			}
			if uploadErr != nil {
				item.Status = StatusFailed
				item.ErrorMsg = uploadErr.Error()
				continue
			}
			if item.Source.DeleteStaged && item.Source.LocalPath != "" {
				_ = os.Remove(item.Source.LocalPath)
			}
			item.Status = StatusDone
			bytesDone += item.Source.Size
			continue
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
			dirRel := item.DestDirRel
			if dirRel == "" {
				dirRel = item.YearDir + "/" + item.MonthDir
			}
			item.DestRelPath = filepath.ToSlash(filepath.Join(filepath.FromSlash(dirRel), item.DestName))
		}

		shouldMove := (cfg.Action == ActionMove && !item.Source.ReadOnlySrc) || item.Source.DeleteStaged
		var err error
		if convertHEIC {
			err = converter.ConvertHEICToJPG(item.Source.LocalPath, item.DestFullPath, cfg.HEICQuality, item.Source.CaptureTime)
			if err == nil && shouldMove && item.Source.LocalPath != "" && filepath.Clean(item.Source.LocalPath) != filepath.Clean(item.DestFullPath) {
				_ = os.Remove(item.Source.LocalPath)
			}
		} else if shouldMove {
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

		// Optionally write calibrated capture time back into JPEG EXIF without re-encoding pixels.
		if cfg.WriteEXIFTime && item.Source.TimeAdjusted && (item.Source.OrigExt == ".jpg" || item.Source.OrigExt == ".jpeg" || convertHEIC) {
			_ = metadata.WriteJPEGExifDateTime(item.DestFullPath, item.Source.CaptureTime)
		}

		// Record into incremental local archive index (.lumio-index.json) for instant repeat imports.
		if info, serr := os.Stat(item.DestFullPath); serr == nil {
			if h, herr := hashFile(item.DestFullPath); herr == nil {
				archIdx.Record(item.DestRelPath, info.Size(), info.ModTime().Unix(), h)
			}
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
	pairedStems := map[string]bool{}
	for _, it := range plan {
		s.Total++
		s.TotalBytes += it.Source.Size
		switch it.Source.Kind {
		case metadata.MediaVideo:
			s.Videos++
		case metadata.MediaPhoto:
			s.Photos++
		}
		dirKey := it.DestDirRel
		if dirKey == "" {
			dirKey = it.YearDir + "/" + it.MonthDir
		}
		ym[dirKey] = true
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
		if it.PairedLive {
			stem := strings.TrimSuffix(it.DestName, filepath.Ext(it.DestName))
			pairedStems[dirKey+"/"+stem] = true
		}
	}
	s.LivePairs = len(pairedStems)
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
