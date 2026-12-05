package devices

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/locales"
)

// Platform identifies whether a connected mobile device is iOS, Android, or Mounted Storage.
type Platform string

const (
	PlatformIOS     Platform = "iOS"
	PlatformAndroid Platform = "Android"
	PlatformMounted Platform = "Storage"
)

// Transport identifies how Lumio communicates with the device.
type Transport string

const (
	TransportADB     Transport = "ADB"
	TransportAFC     Transport = "AFC"
	TransportWPD     Transport = "WPD"
	TransportMounted Transport = "Mounted"
	TransportUSBMux  Transport = "USBMux"
)

// Device represents a detected iPhone/iPad, Android phone, or mounted DCIM volume.
type Device struct {
	ID         string
	Name       string
	Serial     string
	Platform   Platform
	Transport  Transport
	MountRoot  string
	ToolPath   string
	Ready      bool
	StatusHint string
}

// RemoteFile describes one photo or video on a connected USB device.
type RemoteFile struct {
	DeviceID   string
	RemotePath string
	Name       string
	DirGroup   string
	Size       int64
	ModTime    time.Time
	Kind       metadata.MediaKind
}

// Discover scans for connected Apple (iPhone/iPad) and Android devices as well as external DCIM mounts.
func Discover(ctx context.Context) []Device {
	var all []Device

	// 1. Android USB via ADB (works on both Windows and macOS).
	adbDevs := detectADBDevices(ctx)
	all = append(all, adbDevs...)

	// 2. Apple iOS USB via pure-Go usbmuxd + optional afcclient.
	muxDevs := listUSBMuxDevices()
	afcPath := findAFCClientPath()
	wpdDevs := detectWPDDevices(ctx)

	hasIOSWPD := false
	for _, wd := range wpdDevs {
		if wd.Platform == PlatformIOS {
			hasIOSWPD = true
		}
	}

	for _, md := range muxDevs {
		// On Windows, if WPD already exposes the iPhone DCIM folder, prefer WPD unless afcclient is installed.
		if runtime.GOOS == "windows" && hasIOSWPD && afcPath == "" {
			continue
		}
		name := findIDeviceName(ctx, md.SerialNumber)
		if name == "" {
			short := md.SerialNumber
			if len(short) > 8 {
				short = short[:8] + "…"
			}
			name = "Apple iPhone / iPad (" + short + ")"
		}
		if afcPath != "" {
			all = append(all, Device{
				ID:         "afc:" + md.SerialNumber,
				Name:       name,
				Serial:     md.SerialNumber,
				Platform:   PlatformIOS,
				Transport:  TransportAFC,
				ToolPath:   afcPath,
				Ready:      true,
				StatusHint: locales.DevHintAFCReady(),
			})
		} else {
			hint := locales.DevHintUSBMuxMac()
			if runtime.GOOS == "windows" {
				hint = locales.DevHintUSBMuxWin()
			}
			all = append(all, Device{
				ID:         "usbmux:" + md.SerialNumber,
				Name:       name,
				Serial:     md.SerialNumber,
				Platform:   PlatformIOS,
				Transport:  TransportUSBMux,
				Ready:      false,
				StatusHint: hint,
			})
		}
	}

	// 3. Windows Portable Devices (MTP/PTP for Android & iPhone on Windows).
	for _, wd := range wpdDevs {
		// Avoid duplicating an Android phone already connected in Ready state via ADB?
		// Keep WPD available too if ADB is absent; if ADB is ready, mark clearly so user can pick either.
		all = append(all, wd)
	}

	// 4. Mounted external volumes containing a DCIM directory (SD cards, USB OTG, ifuse mounts).
	all = append(all, detectMountedDCIMVolumes()...)

	return all
}

func detectMountedDCIMVolumes() []Device {
	var out []Device
	if runtime.GOOS == "darwin" {
		entries, err := os.ReadDir("/Volumes")
		if err != nil {
			return nil
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			volPath := filepath.Join("/Volumes", e.Name())
			dcim := filepath.Join(volPath, "DCIM")
			if info, err := os.Stat(dcim); err == nil && info.IsDir() {
				out = append(out, Device{
					ID:         "mount:" + volPath,
					Name:       locales.DevNameMountedMac(e.Name()),
					Serial:     volPath,
					Platform:   PlatformMounted,
					Transport:  TransportMounted,
					MountRoot:  dcim,
					Ready:      true,
					StatusHint: locales.DevHintMounted(dcim),
				})
			}
		}
	} else if runtime.GOOS == "windows" {
		// Check drive letters D:..Z: for DCIM folder (skipping C: system drive).
		for ch := byte('D'); ch <= byte('Z'); ch++ {
			drive := string(ch) + `:\`
			dcim := filepath.Join(drive, "DCIM")
			if info, err := os.Stat(dcim); err == nil && info.IsDir() {
				out = append(out, Device{
					ID:         "mount:" + drive,
					Name:       locales.DevNameMountedWin(string(ch)),
					Serial:     drive,
					Platform:   PlatformMounted,
					Transport:  TransportMounted,
					MountRoot:  dcim,
					Ready:      true,
					StatusHint: locales.DevHintMounted(dcim),
				})
			}
		}
	} else if runtime.GOOS == "linux" {
		out = append(out, detectLinuxMountedDCIMVolumes()...)
	}
	return out
}

func detectLinuxMountedDCIMVolumes() []Device {
	var roots []string
	if user := strings.TrimSpace(os.Getenv("USER")); user != "" {
		roots = append(roots, filepath.Join("/media", user), filepath.Join("/run/media", user))
	}
	roots = append(roots, "/media", "/mnt")
	if uid := os.Getuid(); uid >= 0 {
		roots = append(roots, filepath.Join("/run/user", strconv.Itoa(uid), "gvfs"))
	}
	return scanLinuxMountRoots(roots)
}

func scanLinuxMountRoots(roots []string) []Device {
	var out []Device
	seen := map[string]bool{}

	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		isGVFS := filepath.Base(root) == "gvfs"
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
				continue
			}
			volPath := filepath.Join(root, e.Name())
			dcim := findDCIMDir(volPath, 2)
			if dcim == "" || seen[dcim] {
				continue
			}
			seen[dcim] = true

			plat := PlatformMounted
			displayName := locales.DevNameMountedMac(e.Name())
			lowerName := strings.ToLower(e.Name())
			if isGVFS {
				switch {
				case strings.HasPrefix(lowerName, "afc:"):
					// GVFS AFC mount of an iPhone/iPad: mark as iOS so delete guard remains strictly read-only.
					plat = PlatformIOS
					displayName = "Apple iPhone / iPad (GVFS)"
				case strings.HasPrefix(lowerName, "mtp:"), strings.HasPrefix(lowerName, "gphoto2:"):
					plat = PlatformAndroid
					displayName = e.Name()
				}
			}

			out = append(out, Device{
				ID:         "mount:" + dcim,
				Name:       displayName,
				Serial:     volPath,
				Platform:   plat,
				Transport:  TransportMounted,
				MountRoot:  dcim,
				Ready:      true,
				StatusHint: locales.DevHintMounted(dcim),
			})
		}
	}
	return out
}

func findDCIMDir(base string, maxDepth int) string {
	direct := filepath.Join(base, "DCIM")
	if info, err := os.Stat(direct); err == nil && info.IsDir() {
		return direct
	}
	if maxDepth <= 1 {
		return ""
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if found := findDCIMDir(filepath.Join(base, e.Name()), maxDepth-1); found != "" {
			return found
		}
	}
	return ""
}

// ScanAndStage pulls or scans media from a connected device into stagingBaseDir so full EXIF/QuickTime
// capture timestamps can be extracted accurately before organizing.
func ScanAndStage(
	ctx context.Context,
	dev Device,
	stagingBaseDir string,
	onProgress func(organizer.ProgressEvent),
) ([]organizer.SourceItem, string, error) {
	if dev.Transport == TransportMounted && dev.MountRoot != "" {
		items, err := organizer.ScanLocalPaths(ctx, []string{dev.MountRoot}, "", onProgress)
		for i := range items {
			items[i].ReadOnlySrc = true
			items[i].DevicePlatform = string(dev.Platform)
			items[i].DeviceTransport = string(dev.Transport)
			items[i].DeviceSerial = dev.Serial
		}
		return items, "", err
	}

	if !dev.Ready {
		return nil, "", fmt.Errorf("%s — %s", dev.Name, dev.StatusHint)
	}

	if onProgress != nil {
		onProgress(organizer.ProgressEvent{
			Phase:       locales.ProgressReadPhoneList(),
			CurrentFile: dev.Name,
		})
	}

	var remoteFiles []RemoteFile
	var err error
	switch dev.Transport {
	case TransportADB:
		remoteFiles, err = listADBMedia(ctx, dev)
	case TransportAFC:
		remoteFiles, err = listAFCMedia(ctx, dev)
	case TransportWPD:
		remoteFiles, err = listWPDMedia(ctx, dev)
	default:
		return nil, "", fmt.Errorf("%s", locales.ErrUnsupportedProtocol(string(dev.Transport)))
	}
	if err != nil {
		return nil, "", err
	}
	if len(remoteFiles) == 0 {
		return nil, "", nil
	}

	if strings.TrimSpace(stagingBaseDir) == "" {
		stagingBaseDir = os.TempDir()
	}
	stageDir := filepath.Join(stagingBaseDir, fmt.Sprintf(".lumio-usb-stage-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return nil, "", fmt.Errorf("%s", locales.ErrCreateStageDir(err.Error()))
	}

	var bytesTotal int64
	for _, rf := range remoteFiles {
		bytesTotal += rf.Size
	}

	var bytesDone int64
	items := make([]organizer.SourceItem, 0, len(remoteFiles))
	total := len(remoteFiles)

	for i, rf := range remoteFiles {
		if ctx.Err() != nil {
			_ = os.RemoveAll(stageDir)
			return nil, "", ctx.Err()
		}
		if onProgress != nil {
			onProgress(organizer.ProgressEvent{
				Phase:       locales.ProgressPullPhone(dev.Name, i+1, total),
				Current:     i + 1,
				Total:       total,
				CurrentFile: rf.Name,
				BytesDone:   bytesDone,
				BytesTotal:  bytesTotal,
			})
		}

		slotDir := filepath.Join(stageDir, strconv.Itoa(i))
		if err := os.MkdirAll(slotDir, 0o755); err != nil {
			continue
		}
		localPath := filepath.Join(slotDir, rf.Name)

		var pullErr error
		switch dev.Transport {
		case TransportADB:
			pullErr = pullADBFile(ctx, dev, rf.RemotePath, localPath)
		case TransportAFC:
			pullErr = pullAFCFile(ctx, dev, rf.RemotePath, localPath)
		case TransportWPD:
			pullErr = pullWPDFile(ctx, dev, rf.RemotePath, localPath)
			// WPD CopyHere writes using the item's native filename inside slotDir; locate the written file.
			if pullErr == nil {
				if entries, rerr := os.ReadDir(slotDir); rerr == nil && len(entries) > 0 {
					localPath = filepath.Join(slotDir, entries[0].Name())
				}
			}
		}
		if pullErr != nil {
			continue
		}

		info, statErr := os.Stat(localPath)
		if statErr != nil || info.Size() == 0 {
			continue
		}

		metaRes, metaErr := metadata.ExtractFromFile(localPath, rf.Name, rf.ModTime)
		if metaErr != nil {
			continue
		}

		bytesDone += info.Size()
		items = append(items, organizer.SourceItem{
			ID:            fmt.Sprintf("%s:%s", dev.ID, rf.RemotePath),
			OrigName:      rf.Name,
			OrigExt:       strings.ToLower(filepath.Ext(rf.Name)),
			SourceGroup:   dev.ID + ":" + rf.DirGroup,
			LocalPath:     localPath,
			DisplaySource: fmt.Sprintf("[%s] %s/%s", dev.Name, rf.DirGroup, rf.Name),
			Size:          info.Size(),
			Kind:          metaRes.Kind,
			CaptureTime:      metaRes.CaptureTime,
			TimeSource:       metaRes.Source,
			CameraMake:        metaRes.CameraMake,
			CameraModel:       metaRes.CameraModel,
			CameraLabel:       metadata.FormatCameraName(metaRes.CameraMake, metaRes.CameraModel),
			MotionPhoto:       metaRes.MotionPhoto,
			MotionVideoOffset: metaRes.MotionVideoOffset,
			IsScreenshot:      metaRes.IsScreenshot,
			ReadOnlySrc:       true,
			DeleteStaged:     true,
			DevicePlatform:   string(dev.Platform),
			DeviceTransport:  string(dev.Transport),
			DeviceSerial:     dev.Serial,
			DeviceToolPath:   dev.ToolPath,
			DeviceRemotePath: rf.RemotePath,
		})
	}

	return items, stageDir, nil
}

// DeleteDeviceOriginals deletes verified original files on supported devices
// (Android ADB and Mounted DCIM storage). iPhone/iOS items are strictly ignored.
func DeleteDeviceOriginals(
	ctx context.Context,
	items []organizer.SourceItem,
	onProgress func(organizer.ProgressEvent),
) (deleted int, failed int) {
	type adbKey struct {
		tool   string
		serial string
	}
	adbGroups := map[adbKey][]string{}
	var mountedPaths []string

	for _, it := range items {
		if !it.CanDeleteDeviceOriginal() {
			continue
		}
		switch it.DeviceTransport {
		case string(TransportADB):
			k := adbKey{tool: it.DeviceToolPath, serial: it.DeviceSerial}
			adbGroups[k] = append(adbGroups[k], it.DeviceRemotePath)
		case string(TransportMounted):
			mountedPaths = append(mountedPaths, it.LocalPath)
		}
	}

	total := len(mountedPaths)
	for _, list := range adbGroups {
		total += len(list)
	}
	if total == 0 {
		return 0, 0
	}

	done := 0
	for _, p := range mountedPaths {
		if ctx.Err() != nil {
			break
		}
		done++
		if onProgress != nil {
			onProgress(organizer.ProgressEvent{
				Phase:       locales.ProgressDeletingDevice(),
				Current:     done,
				Total:       total,
				CurrentFile: filepath.Base(p),
			})
		}
		if err := os.Remove(p); err == nil || os.IsNotExist(err) {
			deleted++
		} else {
			failed++
		}
	}

	for key, paths := range adbGroups {
		if ctx.Err() != nil {
			break
		}
		d, f := deleteADBFiles(ctx, key.tool, key.serial, paths, func(file string) {
			done++
			if onProgress != nil {
				onProgress(organizer.ProgressEvent{
					Phase:       locales.ProgressDeletingDevice(),
					Current:     done,
					Total:       total,
					CurrentFile: file,
				})
			}
		})
		deleted += d
		failed += f
	}
	return deleted, failed
}

// DiagnosticSummary returns a concise human-readable summary of available USB helper tools on this OS.
func DiagnosticSummary() string {
	return DiagnosticSummaryIn("")
}

// DiagnosticSummaryIn returns the diagnostic summary localized for the given BCP 47 tag
// (or the active app locale when empty).
func DiagnosticSummaryIn(locale string) string {
	if locale == "" {
		locale = i18n.Locale()
	}
	m := locales.In(locale)
	var parts []string
	if findADBPath() != "" {
		parts = append(parts, m.DiagADBReady())
	} else {
		parts = append(parts, m.DiagADBMissing())
	}
	if runtime.GOOS == "windows" {
		parts = append(parts, m.DiagWPDReady())
	} else {
		if findAFCClientPath() != "" {
			parts = append(parts, m.DiagAFCReady())
		} else if runtime.GOOS == "linux" {
			parts = append(parts, m.DiagAFCMissingLinux())
		} else {
			parts = append(parts, m.DiagAFCMissing())
		}
	}
	return strings.Join(parts, "  ·  ")
}
