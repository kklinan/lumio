//go:build linux

package metadata

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func fileBirthTime(path string, _ os.FileInfo) (time.Time, bool) {
	if path == "" {
		return time.Time{}, false
	}
	var stx unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &stx); err != nil {
		return time.Time{}, false
	}
	if stx.Mask&unix.STATX_BTIME != 0 && stx.Btime.Sec > 0 {
		t := time.Unix(stx.Btime.Sec, int64(stx.Btime.Nsec)).In(time.Local)
		if isValidYear(t.Year()) {
			return t, true
		}
	}
	return time.Time{}, false
}
