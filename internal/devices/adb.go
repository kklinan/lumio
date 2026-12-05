package devices

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"lumio/internal/metadata"
	"lumio/locales"
)

func findADBPath() string {
	binName := "adb"
	if runtime.GOOS == "windows" {
		binName = "adb.exe"
	}
	if p, err := exec.LookPath(binName); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	var candidates []string
	if runtime.GOOS == "windows" {
		localApp := os.Getenv("LOCALAPPDATA")
		candidates = []string{
			filepath.Join(localApp, "Android", "Sdk", "platform-tools", "adb.exe"),
			filepath.Join(home, "AppData", "Local", "Android", "Sdk", "platform-tools", "adb.exe"),
			`C:\Android\platform-tools\adb.exe`,
			`C:\platform-tools\adb.exe`,
			filepath.Join(home, "scoop", "shims", "adb.exe"),
		}
	} else {
		candidates = []string{
			"/opt/homebrew/bin/adb",
			"/usr/local/bin/adb",
			"/usr/bin/adb",
			filepath.Join(home, "Library", "Android", "sdk", "platform-tools", "adb"),
			filepath.Join(home, "Android", "Sdk", "platform-tools", "adb"),
			filepath.Join(home, "Android", "sdk", "platform-tools", "adb"),
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func detectADBDevices(ctx context.Context) []Device {
	adb := findADBPath()
	if adb == "" {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, adb, "devices", "-l")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	var list []Device
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		serial := fields[0]
		state := fields[1]
		model := ""
		for _, f := range fields[2:] {
			if after, ok := strings.CutPrefix(f, "model:"); ok {
				model = strings.ReplaceAll(after, "_", " ")
			}
		}

		dev := Device{
			ID:        "adb:" + serial,
			Serial:    serial,
			Platform:  PlatformAndroid,
			Transport: TransportADB,
			ToolPath:  adb,
		}
		switch state {
		case "device":
			dev.Ready = true
			brand := queryADBProp(ctx, adb, serial, "ro.product.manufacturer")
			mkt := queryADBProp(ctx, adb, serial, "ro.product.marketname")
			if mkt != "" {
				dev.Name = mkt
			} else if brand != "" && model != "" {
				if strings.HasPrefix(strings.ToLower(model), strings.ToLower(brand)) {
					dev.Name = model
				} else {
					dev.Name = brand + " " + model
				}
			} else if model != "" {
				dev.Name = model
			} else {
				dev.Name = locales.DevNameAndroid(serial)
			}
			dev.StatusHint = locales.DevHintADBReady()
		case "unauthorized":
			dev.Ready = false
			dev.Name = locales.DevNameAndroid(serial)
			dev.StatusHint = locales.DevHintADBUnauth()
		default:
			dev.Ready = false
			dev.Name = locales.DevNameAndroid(serial)
			dev.StatusHint = locales.DevHintADBState(state)
		}
		list = append(list, dev)
	}
	return list
}

func queryADBProp(ctx context.Context, adb, serial, prop string) string {
	cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(cctx, adb, "-s", serial, "shell", "getprop", prop)
	hideCmdWindow(cmd)
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func listADBMedia(ctx context.Context, dev Device) ([]RemoteFile, error) {
	adb := dev.ToolPath
	if adb == "" {
		adb = findADBPath()
	}
	if adb == "" {
		return nil, fmt.Errorf("%s", locales.ErrADBNotFound())
	}

	// Query path, byte size, and mtime epoch across common Android gallery directories.
	script := `for d in /sdcard/DCIM /sdcard/Pictures /sdcard/Movies; do [ -d "$d" ] && find "$d" -type f 2>/dev/null; done`
	cmd := exec.CommandContext(ctx, adb, "-s", dev.Serial, "shell", script)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("%s", locales.ErrADBList(err.Error()))
	}

	var paths []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		p := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "\r"))
		if p == "" {
			continue
		}
		base := filepath.Base(p)
		if strings.HasPrefix(base, ".") || strings.Contains(p, "/.thumbnails/") || strings.Contains(p, "/.trashed") {
			continue
		}
		if metadata.ClassifyExtension(base) == metadata.MediaUnknown {
			continue
		}
		paths = append(paths, p)
	}

	// Batch stat in chunks of 100 to obtain size and modification time rapidly.
	files := make([]RemoteFile, 0, len(paths))
	const batchSize = 100
	for start := 0; start < len(paths); start += batchSize {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		end := min(start+batchSize, len(paths))
		chunk := paths[start:end]
		statMap := statADBPaths(ctx, adb, dev.Serial, chunk)
		for _, p := range chunk {
			st := statMap[p]
			base := filepath.Base(p)
			files = append(files, RemoteFile{
				DeviceID:   dev.ID,
				RemotePath: p,
				Name:       base,
				DirGroup:   filepath.ToSlash(filepath.Dir(p)),
				Size:       st.size,
				ModTime:    st.mtime,
				Kind:       metadata.ClassifyExtension(base),
			})
		}
	}
	return files, nil
}

type adbStat struct {
	size  int64
	mtime time.Time
}

func statADBPaths(ctx context.Context, adb, serial string, paths []string) map[string]adbStat {
	res := make(map[string]adbStat, len(paths))
	var quoted []string
	for _, p := range paths {
		escaped := strings.ReplaceAll(p, `'`, `'\''`)
		quoted = append(quoted, "'"+escaped+"'")
	}
	cmdStr := "stat -c '%s|%Y|%n' " + strings.Join(quoted, " ") + " 2>/dev/null"
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "shell", cmdStr)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return res
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "\r"))
		p1 := strings.IndexByte(line, '|')
		if p1 <= 0 {
			continue
		}
		rest := line[p1+1:]
		p2 := strings.IndexByte(rest, '|')
		if p2 <= 0 {
			continue
		}
		sz, _ := strconv.ParseInt(line[:p1], 10, 64)
		sec, _ := strconv.ParseInt(rest[:p2], 10, 64)
		name := rest[p2+1:]
		var mt time.Time
		if sec > 0 {
			mt = time.Unix(sec, 0).In(time.Local)
		}
		res[name] = adbStat{size: sz, mtime: mt}
	}
	return res
}

func pullADBFile(ctx context.Context, dev Device, remotePath, localDest string) error {
	adb := dev.ToolPath
	if adb == "" {
		adb = findADBPath()
	}
	if adb == "" {
		return fmt.Errorf("%s", locales.ErrADBNotFound())
	}
	cmd := exec.CommandContext(ctx, adb, "-s", dev.Serial, "pull", remotePath, localDest)
	hideCmdWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s", locales.ErrADBPull(filepath.Base(remotePath), strings.TrimSpace(string(out))))
	}
	return nil
}

func deleteADBFiles(ctx context.Context, toolPath, serial string, remotePaths []string, onEach func(name string)) (deleted int, failed int) {
	adb := toolPath
	if adb == "" {
		adb = findADBPath()
	}
	if adb == "" || serial == "" || len(remotePaths) == 0 {
		return 0, len(remotePaths)
	}

	const batchSize = 40
	var deletedPaths []string
	for start := 0; start < len(remotePaths); start += batchSize {
		if ctx.Err() != nil {
			break
		}
		end := min(start+batchSize, len(remotePaths))
		chunk := remotePaths[start:end]
		if runADBRm(ctx, adb, serial, chunk) == nil {
			for _, p := range chunk {
				deleted++
				deletedPaths = append(deletedPaths, p)
				if onEach != nil {
					onEach(filepath.Base(p))
				}
			}
			continue
		}
		// Fallback to per-file deletion so one error does not hide other successes.
		for _, p := range chunk {
			if ctx.Err() != nil {
				break
			}
			if runADBRm(ctx, adb, serial, []string{p}) == nil {
				deleted++
				deletedPaths = append(deletedPaths, p)
			} else {
				failed++
			}
			if onEach != nil {
				onEach(filepath.Base(p))
			}
		}
	}

	if len(deletedPaths) > 0 {
		refreshAndroidMediaStore(ctx, adb, serial, deletedPaths)
	}
	return deleted, failed
}

func runADBRm(ctx context.Context, adb, serial string, paths []string) error {
	quoted := make([]string, 0, len(paths))
	for _, p := range paths {
		escaped := strings.ReplaceAll(p, `'`, `'\''`)
		quoted = append(quoted, "'"+escaped+"'")
	}
	cmd := exec.CommandContext(ctx, adb, "-s", serial, "shell", "rm -f "+strings.Join(quoted, " "))
	hideCmdWindow(cmd)
	return cmd.Run()
}

func refreshAndroidMediaStore(ctx context.Context, adb, serial string, deletedPaths []string) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Android 10+ MediaStore volume rescan
	cmd := exec.CommandContext(cctx, adb, "-s", serial, "shell", "content call --uri content://media/external --method scan_volume --arg external_primary")
	hideCmdWindow(cmd)
	_ = cmd.Run()

	// Also broadcast MEDIA_SCANNER_SCAN_FILE for a small number of files (older Android versions)
	limit := min(len(deletedPaths), 20)
	for i := 0; i < limit; i++ {
		escaped := strings.ReplaceAll(deletedPaths[i], `'`, `'\''`)
		bc := exec.CommandContext(cctx, adb, "-s", serial, "shell", "am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d 'file://"+escaped+"'")
		hideCmdWindow(bc)
		_ = bc.Run()
	}
}
