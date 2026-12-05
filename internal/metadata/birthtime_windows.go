//go:build windows

package metadata

import (
	"os"
	"syscall"
	"time"
)

func fileBirthTime(_ string, info os.FileInfo) (time.Time, bool) {
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		ns := d.CreationTime.Nanoseconds()
		if ns > 0 {
			t := time.Unix(0, ns).In(time.Local)
			if isValidYear(t.Year()) {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
