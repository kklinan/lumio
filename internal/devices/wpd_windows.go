//go:build windows

package devices

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lumio/internal/metadata"
)

// detectWPDDevices enumerates Windows Portable Devices (MTP/PTP phones: both Apple iPhone and Android)
// via the native Windows Shell.Application COM namespace without requiring cgo or external drivers.
func detectWPDDevices(ctx context.Context) []Device {
	const psScript = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$sh = New-Object -ComObject Shell.Application
$pc = $sh.NameSpace(17)
if ($null -ne $pc) {
  foreach ($item in $pc.Items()) {
    if (-not $item.IsFileSystem -and $item.IsFolder) {
      $t = [string]$item.Type
      $n = [string]$item.Name
      $p = [string]$item.Path
      if ($p -like '*usb*' -or $t -match 'Phone|Portable|Apple|iPhone|iPad|MTP|移动|便携') {
        Write-Output "$n|$t|$p"
      }
    }
  }
}`
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	var devs []Device
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 || parts[0] == "" || parts[2] == "" {
			continue
		}
		name, typStr, shellPath := parts[0], parts[1], parts[2]
		plat := PlatformAndroid
		lower := strings.ToLower(name + " " + typStr)
		if strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad") || strings.Contains(lower, "apple") {
			plat = PlatformIOS
		}
		devs = append(devs, Device{
			ID:         "wpd:" + shellPath,
			Name:       name,
			Serial:     shellPath,
			Platform:   plat,
			Transport:  TransportWPD,
			Ready:      true,
			StatusHint: "已通过 Windows 便携设备 (MTP/PTP) 连接",
		})
	}
	return devs
}

func listWPDMedia(ctx context.Context, dev Device) ([]RemoteFile, error) {
	escapedDevicePath := strings.ReplaceAll(dev.Serial, "'", "''")
	psScript := fmt.Sprintf(`[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$sh = New-Object -ComObject Shell.Application
$pc = $sh.NameSpace(17)
$devItem = $null
foreach ($it in $pc.Items()) {
  if ([string]$it.Path -eq '%s') { $devItem = $it; break }
}
if ($null -eq $devItem) { exit 2 }
function Walk-MTP($folder, $relPrefix, $depth) {
  if ($null -eq $folder -or $depth -gt 5) { return }
  foreach ($f in $folder.Items()) {
    $name = [string]$f.Name
    $cur = if ($relPrefix -eq '') { $name } else { "$relPrefix/$name" }
    if ($f.IsFolder) {
      if ($depth -eq 0 -or $cur -match '(?i)(DCIM|Pictures|Movies|Camera|100|APPLE|Internal|内部存储|共享存储|Phone)') {
        Walk-MTP $f.GetFolder $cur ($depth + 1)
      }
    } else {
      Write-Output "$cur|$($f.Size)|$($f.Path)"
    }
  }
}
Walk-MTP $devItem.GetFolder '' 0
`, escapedDevicePath)

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("无法读取手机 MTP 存储目录，请确认手机已解锁并开启「文件传输 / 允许访问照片」")
	}

	var files []RemoteFile
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 {
			continue
		}
		relPath, szStr, itemShellPath := parts[0], parts[1], parts[2]
		base := filepath.Base(relPath)
		// Some MTP views omit extensions in Name; check Path fallback if needed.
		kind := metadata.ClassifyExtension(base)
		if kind == metadata.MediaUnknown {
			continue
		}
		sz, _ := strconv.ParseInt(szStr, 10, 64)
		files = append(files, RemoteFile{
			DeviceID:   dev.ID,
			RemotePath: itemShellPath,
			Name:       base,
			DirGroup:   filepath.ToSlash(filepath.Dir(relPath)),
			Size:       sz,
			Kind:       kind,
		})
	}
	return files, nil
}

func pullWPDFile(ctx context.Context, _ Device, remoteItemShellPath, localDest string) error {
	destDir := filepath.Dir(localDest)
	escapedItem := strings.ReplaceAll(remoteItemShellPath, "'", "''")
	escapedDestDir := strings.ReplaceAll(destDir, "'", "''")

	// Copy item into a dedicated per-file sub-staging dir via Shell.Application CopyHere so we know the exact output file.
	psScript := fmt.Sprintf(`[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$sh = New-Object -ComObject Shell.Application
$dst = $sh.NameSpace('%s')
$srcDir = Split-Path -Path '%s' -Parent
$srcLeaf = Split-Path -Path '%s' -Leaf
$folder = $sh.NameSpace($srcDir)
if ($null -eq $folder -or $null -eq $dst) { exit 2 }
$item = $folder.ParseName($srcLeaf)
if ($null -eq $item) { exit 3 }
$dst.CopyHere($item, 20)
`, escapedDestDir, escapedItem, escapedItem)

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	hideCmdWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("Windows MTP 复制失败: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
