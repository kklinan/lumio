//go:build !darwin && !windows && !linux

package metadata

import (
	"os"
	"time"
)

func fileBirthTime(_ string, _ os.FileInfo) (time.Time, bool) {
	return time.Time{}, false
}
