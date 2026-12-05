//go:build darwin

package metadata

import (
	"os"
	"syscall"
	"time"
)

func fileBirthTime(_ string, info os.FileInfo) (time.Time, bool) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		sec, nsec := st.Birthtimespec.Sec, st.Birthtimespec.Nsec
		if sec > 0 {
			t := time.Unix(sec, nsec).In(time.Local)
			if isValidYear(t.Year()) {
				return t, true
			}
		}
	}
	return time.Time{}, false
}
