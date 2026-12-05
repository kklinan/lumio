//go:build darwin

package metadata

import (
	"strings"

	"golang.org/x/sys/unix"
)

func hasOSScreenshotAttr(path string) bool {
	if path == "" {
		return false
	}
	// 1. Native macOS screenshots (Cmd+Shift+3/4/5) always carry kMDItemIsScreenCapture.
	if sz, err := unix.Getxattr(path, "com.apple.metadata:kMDItemIsScreenCapture", nil); err == nil && sz > 0 {
		return true
	}
	// 2. Popular macOS screenshot tools (Xnip, CleanShot, Snipaste, PixPin, Shottr) tag com.apple.quarantine.
	if sz, err := unix.Getxattr(path, "com.apple.quarantine", nil); err == nil && sz > 0 && sz <= 4096 {
		buf := make([]byte, sz)
		if n, err := unix.Getxattr(path, "com.apple.quarantine", buf); err == nil && n > 0 {
			lower := strings.ToLower(string(buf[:n]))
			for _, app := range []string{"xnip", "cleanshot", "snipaste", "pixpin", "shottr", "screencapture"} {
				if strings.Contains(lower, app) {
					return true
				}
			}
		}
	}
	return false
}
