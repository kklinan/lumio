//go:build !darwin && !windows

package metadata

import (
	"os"
	"time"
)

func fileBirthTime(_ os.FileInfo) (time.Time, bool) {
	return time.Time{}, false
}
