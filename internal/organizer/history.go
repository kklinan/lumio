package organizer

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"lumio/internal/index"
)

const maxHistoryRecords = 50

// OpEntry records a single completed file archive operation for audit and safe undo.
type OpEntry struct {
	SourceID     string     `json:"sourceId"`
	OrigName     string     `json:"origName"`
	SrcPath      string     `json:"srcPath"`
	DestPath     string     `json:"destPath"`
	DestRelPath  string     `json:"destRelPath"`
	Action       ActionMode `json:"action"`
	DestSHA256   string     `json:"destSha256"`
	PreserveTime time.Time  `json:"preserveTime"`
	Reversible   bool       `json:"reversible"`
}

// BatchRecord captures one completed organization batch for history viewing and undo.
type BatchRecord struct {
	ID            string     `json:"id"`
	CreatedAt     time.Time  `json:"createdAt"`
	TargetDir     string     `json:"targetDir"`
	Action        ActionMode `json:"action"`
	Completed     int        `json:"completed"`
	Duplicates    int        `json:"duplicates"`
	Failed        int        `json:"failed"`
	DeviceDeleted int        `json:"deviceDeleted"`
	Undone        bool       `json:"undone"`
	UndoneAt      time.Time  `json:"undoneAt,omitempty"`
	Entries       []OpEntry  `json:"entries"`
}

// ReversibleCount returns how many entries in this batch can be safely reverted.
func (b BatchRecord) ReversibleCount() int {
	n := 0
	for _, e := range b.Entries {
		if e.Reversible {
			n++
		}
	}
	return n
}

// UndoSummary reports the outcome of reverting a BatchRecord.
type UndoSummary struct {
	Reverted int
	Skipped  int
	Failed   int
}

// BuildBatchRecord builds a persistent BatchRecord from a finished execution plan.
// Items whose only remaining copy is the archived destination (e.g. staged LAN/USB files
// or deleted device originals) are marked Reversible=false so Undo never causes data loss.
func BuildBatchRecord(plan []PlanItem, summary Summary, cfg Config, deviceDeleted int) BatchRecord {
	now := time.Now()
	rec := BatchRecord{
		ID:            fmt.Sprintf("batch-%d", now.UnixNano()),
		CreatedAt:     now,
		TargetDir:     cfg.TargetDir,
		Action:        cfg.Action,
		Completed:     summary.Completed,
		Duplicates:    summary.Duplicates,
		Failed:        summary.Failed,
		DeviceDeleted: deviceDeleted,
	}

	for _, it := range plan {
		if it.Status != StatusDone || it.DestFullPath == "" {
			continue
		}
		h, _ := hashFile(it.DestFullPath)
		effectiveAction := ActionCopy
		reversible := true
		if cfg.WebDAV.Active() {
			// Remote WebDAV uploads are not reverted automatically via local filesystem paths.
			effectiveAction = ActionCopy
			reversible = false
		} else if it.Source.DeleteStaged {
			// Staged temp copy was moved into TargetDir; deleting DestPath would lose the only local copy.
			effectiveAction = ActionMove
			reversible = false
		} else if cfg.Action == ActionMove && !it.Source.ReadOnlySrc {
			effectiveAction = ActionMove
			reversible = it.Source.LocalPath != ""
		} else if cfg.DeleteDeviceOriginals && it.Source.CanDeleteDeviceOriginal() && deviceDeleted > 0 {
			// Device original was deleted after archiving; do not delete the archived copy on undo.
			effectiveAction = ActionCopy
			reversible = false
		}

		rec.Entries = append(rec.Entries, OpEntry{
			SourceID:     it.Source.ID,
			OrigName:     it.Source.OrigName,
			SrcPath:      it.Source.LocalPath,
			DestPath:     it.DestFullPath,
			DestRelPath:  it.DestRelPath,
			Action:       effectiveAction,
			DestSHA256:   h,
			PreserveTime: it.Source.CaptureTime,
			Reversible:   reversible,
		})
	}
	return rec
}

// UndoBatch safely reverses a previously executed BatchRecord:
// - ActionCopy: verifies destination SHA-256 still matches and removes the created copy.
// - ActionMove: verifies destination SHA-256 and non-collision at SrcPath, then moves it back.
// Empty subdirectories created inside TargetDir are pruned automatically.
func UndoBatch(ctx context.Context, rec BatchRecord, onProgress func(ProgressEvent)) (UndoSummary, error) {
	var sum UndoSummary
	archIdx := index.Load(rec.TargetDir)
	defer func() { _ = archIdx.Save() }()
	total := len(rec.Entries)
	for i := total - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}
		e := rec.Entries[i]
		step := total - i
		if onProgress != nil {
			onProgress(ProgressEvent{
				Current:     step,
				Total:       total,
				CurrentFile: e.OrigName,
			})
		}

		if !e.Reversible || e.DestPath == "" {
			sum.Skipped++
			continue
		}
		if _, err := os.Stat(e.DestPath); err != nil {
			sum.Skipped++
			continue
		}
		if e.DestSHA256 != "" {
			curHash, err := hashFile(e.DestPath)
			if err != nil || curHash != e.DestSHA256 {
				// Destination was modified externally; refuse to overwrite/delete it.
				sum.Skipped++
				continue
			}
		}

		switch e.Action {
		case ActionCopy:
			if err := os.Remove(e.DestPath); err != nil {
				sum.Failed++
				continue
			}
			pruneEmptyParents(filepath.Dir(e.DestPath), rec.TargetDir)
			archIdx.Remove(e.DestRelPath)
			sum.Reverted++
		case ActionMove:
			if e.SrcPath == "" {
				sum.Skipped++
				continue
			}
			if _, err := os.Stat(e.SrcPath); err == nil {
				// Do not overwrite an existing file at the original path.
				sum.Skipped++
				continue
			}
			if err := os.MkdirAll(filepath.Dir(e.SrcPath), 0o755); err != nil {
				sum.Failed++
				continue
			}
			if err := moveFileSafe(e.DestPath, e.SrcPath, e.PreserveTime); err != nil {
				sum.Failed++
				continue
			}
			pruneEmptyParents(filepath.Dir(e.DestPath), rec.TargetDir)
			archIdx.Remove(e.DestRelPath)
			sum.Reverted++
		default:
			sum.Skipped++
		}
	}
	return sum, nil
}

func pruneEmptyParents(dir, stopRoot string) {
	if strings.TrimSpace(dir) == "" || strings.TrimSpace(stopRoot) == "" {
		return
	}
	absStop, err1 := filepath.Abs(stopRoot)
	absDir, err2 := filepath.Abs(dir)
	if err1 != nil || err2 != nil {
		return
	}
	absStop = filepath.Clean(absStop)
	cur := filepath.Clean(absDir)

	for cur != absStop && strings.HasPrefix(cur, absStop+string(filepath.Separator)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			return
		}
		if err := os.Remove(cur); err != nil {
			return
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return
		}
		cur = parent
	}
}

// LoadHistory reads persisted batch history records (newest first).
func LoadHistory(path string) ([]BatchRecord, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var records []BatchRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	return records, nil
}

// SaveHistory atomically writes batch history records, keeping up to maxHistoryRecords newest batches.
func SaveHistory(path string, records []BatchRecord) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	trimmed := slices.Clone(records)
	if len(trimmed) > maxHistoryRecords {
		trimmed = trimmed[:maxHistoryRecords]
	}
	data, err := json.MarshalIndent(trimmed, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
