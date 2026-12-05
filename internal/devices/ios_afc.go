package devices

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"lumio/internal/metadata"
)

func findAFCClientPath() string {
	binName := "afcclient"
	if runtime.GOOS == "windows" {
		binName = "afcclient.exe"
	}
	if p, err := exec.LookPath(binName); err == nil {
		return p
	}
	candidates := []string{
		"/opt/homebrew/bin/afcclient",
		"/usr/local/bin/afcclient",
	}
	if runtime.GOOS == "windows" {
		home, _ := os.UserHomeDir()
		candidates = []string{
			filepath.Join(home, "scoop", "shims", "afcclient.exe"),
			`C:\Program Files\libimobiledevice\afcclient.exe`,
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

func findIDeviceName(ctx context.Context, udid string) string {
	binName := "ideviceinfo"
	if runtime.GOOS == "windows" {
		binName = "ideviceinfo.exe"
	}
	p, err := exec.LookPath(binName)
	if err != nil {
		for _, cand := range []string{"/opt/homebrew/bin/ideviceinfo", "/usr/local/bin/ideviceinfo"} {
			if _, statErr := os.Stat(cand); statErr == nil {
				p = cand
				break
			}
		}
	}
	if p == "" {
		return ""
	}
	cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(cctx, p, "-u", udid, "-k", "DeviceName")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func listAFCMedia(ctx context.Context, dev Device) ([]RemoteFile, error) {
	afc := dev.ToolPath
	if afc == "" {
		afc = findAFCClientPath()
	}
	if afc == "" {
		return nil, fmt.Errorf("未安装 libimobiledevice (afcclient)，在 macOS 上可通过 `brew install libimobiledevice` 安装，或直接使用「局域网扫码上传」传输原图与实况照片")
	}

	subdirs, err := afcReadDir(ctx, afc, dev.Serial, "/DCIM")
	if err != nil {
		return nil, fmt.Errorf("无法读取 iPhone 相册 (/DCIM)，请确认已在手机上点击「信任此电脑」并解锁屏幕: %w", err)
	}

	var files []RemoteFile
	for _, sub := range subdirs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.HasPrefix(sub, ".") {
			continue
		}
		subPath := path.Join("/DCIM", sub)
		entries, err := afcReadDirLong(ctx, afc, dev.Serial, subPath)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if strings.HasPrefix(ent.name, ".") {
				continue
			}
			kind := metadata.ClassifyExtension(ent.name)
			if kind == metadata.MediaUnknown {
				continue
			}
			files = append(files, RemoteFile{
				DeviceID:   dev.ID,
				RemotePath: path.Join(subPath, ent.name),
				Name:       ent.name,
				DirGroup:   subPath,
				Size:       ent.size,
				ModTime:    ent.mtime,
				Kind:       kind,
			})
		}
	}
	return files, nil
}

type afcEntry struct {
	name  string
	size  int64
	mtime time.Time
}

func afcReadDir(ctx context.Context, afc, udid, remoteDir string) ([]string, error) {
	cmd := exec.CommandContext(ctx, afc, "-u", udid, "ls", remoteDir)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var names []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		n := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "/"))
		if n == "" || n == "." || n == ".." {
			continue
		}
		names = append(names, n)
	}
	return names, nil
}

func afcReadDirLong(ctx context.Context, afc, udid, remoteDir string) ([]afcEntry, error) {
	// Try `ls -l` first; fallback to plain `ls` if older afcclient doesn't support `-l`.
	cmd := exec.CommandContext(ctx, afc, "-u", udid, "ls", "-l", remoteDir)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		names, err2 := afcReadDir(ctx, afc, udid, remoteDir)
		if err2 != nil {
			return nil, err2
		}
		res := make([]afcEntry, len(names))
		for i, n := range names {
			res[i] = afcEntry{name: n}
		}
		return res, nil
	}

	var res []afcEntry
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		// Typical afcclient `ls -l` or plain name fallback
		if len(fields) == 1 {
			n := strings.TrimSuffix(fields[0], "/")
			if n != "." && n != ".." {
				res = append(res, afcEntry{name: n})
			}
			continue
		}
		name := strings.TrimSuffix(fields[len(fields)-1], "/")
		if name == "." || name == ".." {
			continue
		}
		var sz int64
		for _, f := range fields {
			if v, err := strconv.ParseInt(f, 10, 64); err == nil && v > 0 {
				sz = v
				break
			}
		}
		res = append(res, afcEntry{name: name, size: sz})
	}
	return res, nil
}

func pullAFCFile(ctx context.Context, dev Device, remotePath, localDest string) error {
	afc := dev.ToolPath
	if afc == "" {
		afc = findAFCClientPath()
	}
	if afc == "" {
		return fmt.Errorf("未找到 afcclient 工具")
	}
	cmd := exec.CommandContext(ctx, afc, "-u", dev.Serial, "get", remotePath, localDest)
	hideCmdWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("读取 iPhone 文件失败 (%s): %s", path.Base(remotePath), strings.TrimSpace(string(out)))
	}
	return nil
}
