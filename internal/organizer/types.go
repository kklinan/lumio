package organizer

import (
	"strings"
	"time"

	"lumio/internal/metadata"
)

// NameFormat controls how organized filenames are formatted inside YYYY/MM/.
type NameFormat string

const (
	// FormatDateTimeSeq names files YYYYMMDDHHmmss<seq> (e.g., 20261126094101001.jpg).
	FormatDateTimeSeq NameFormat = "datetime_seq"
	// FormatDateSeq names files YYYYMMDD<seq> (e.g., 20261126001.jpg).
	FormatDateSeq NameFormat = "date_seq"
)

// ActionMode determines whether source files are copied or moved.
type ActionMode string

const (
	ActionCopy ActionMode = "copy"
	ActionMove ActionMode = "move"
)

// Config holds user-selected organization parameters.
type Config struct {
	TargetDir             string
	Format                NameFormat
	Action                ActionMode
	SkipDuplicates        bool
	PairLivePhotos        bool
	DeleteDeviceOriginals bool // delete originals on Android ADB / Mounted storage after verified archive (never iOS)
}

// SourceItem represents a discovered photo or video ready for planning.
type SourceItem struct {
	ID            string
	OrigName      string
	OrigExt       string // lowercase with leading dot, e.g. ".heic"
	SourceGroup   string // logical directory key for Live Photo stem pairing
	LocalPath     string // path on local disk (or staged path)
	DisplaySource string // human-readable path shown in UI
	Size          int64
	Kind          metadata.MediaKind
	CaptureTime   time.Time
	TimeSource    string
	ReadOnlySrc      bool   // true for USB / staged items where "move" means move staged temp or copy from device
	DeleteStaged     bool   // true if LocalPath is an internal staging file that should be removed after organize
	DevicePlatform   string // "iOS", "Android", "Storage", or "" for local/LAN
	DeviceTransport  string // "ADB", "Mounted", "AFC", "WPD", or ""
	DeviceSerial     string // ADB serial or mount root
	DeviceToolPath   string // helper tool path (e.g. adb)
	DeviceRemotePath string // remote path on Android device
}

// CanDeleteDeviceOriginal reports whether this item supports deleting the original file
// on the source device after verified archiving. Strictly false for iPhone/iOS.
func (s SourceItem) CanDeleteDeviceOriginal() bool {
	if strings.EqualFold(s.DevicePlatform, "iOS") {
		return false
	}
	switch s.DeviceTransport {
	case "ADB":
		return s.DeviceSerial != "" && s.DeviceRemotePath != ""
	case "Mounted":
		return s.LocalPath != ""
	default:
		return false
	}
}

// ItemStatus represents the planned or executed outcome for an item.
type ItemStatus string

const (
	StatusPending   ItemStatus = "待整理"
	StatusDone      ItemStatus = "已完成"
	StatusDuplicate ItemStatus = "重复跳过"
	StatusFailed    ItemStatus = "失败"
)

// PlanItem represents one file's computed destination and execution result.
type PlanItem struct {
	Source       SourceItem
	YearDir      string // e.g. "2026"
	MonthDir     string // e.g. "11"
	DestName     string // e.g. "20261126094101001.heic"
	DestRelPath  string // e.g. "2026/11/20261126094101001.heic"
	DestFullPath string
	PairedLive   bool
	Status       ItemStatus
	ErrorMsg     string
}

// Summary aggregates statistics for a plan or execution run.
type Summary struct {
	Total       int
	Photos      int
	Videos      int
	LivePairs   int
	Planned     int
	Completed   int
	Duplicates  int
	Failed      int
	TotalBytes  int64
	YearMonths  int
	Elapsed     time.Duration
}

// ProgressEvent is emitted during scanning or execution.
type ProgressEvent struct {
	Phase       string
	Current     int
	Total       int
	CurrentFile string
	BytesDone   int64
	BytesTotal  int64
}
