package converter

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"lumio/internal/metadata"
)

const DefaultJPEGQuality = 92

// IsHEICExtension reports whether ext (or filename) is a HEIC/HEIF image.
func IsHEICExtension(nameOrExt string) bool {
	ext := strings.ToLower(strings.TrimSpace(nameOrExt))
	if !strings.HasPrefix(ext, ".") {
		ext = strings.ToLower(filepath.Ext(ext))
	}
	return ext == ".heic" || ext == ".heif"
}

// ClampQuality normalizes JPEG output quality into [50, 100], defaulting to 92.
func ClampQuality(q int) int {
	if q <= 0 {
		return DefaultJPEGQuality
	}
	if q < 50 {
		return 50
	}
	if q > 100 {
		return 100
	}
	return q
}

// BackendName returns the available system HEIC-to-JPG backend name, or "" if none is installed.
func BackendName() string {
	switch runtime.GOOS {
	case "darwin":
		if _, err := os.Stat("/usr/bin/sips"); err == nil {
			return "macOS sips"
		}
	case "linux":
		if _, err := exec.LookPath("heif-convert"); err == nil {
			return "heif-convert"
		}
		if _, err := exec.LookPath("magick"); err == nil {
			return "ImageMagick"
		}
		if _, err := exec.LookPath("convert"); err == nil {
			return "ImageMagick"
		}
	case "windows":
		if _, err := exec.LookPath("magick"); err == nil {
			return "ImageMagick"
		}
		if _, err := exec.LookPath("heif-convert"); err == nil {
			return "heif-convert"
		}
	}
	return ""
}

// Available reports whether a platform HEIC-to-JPG converter is ready on this machine.
func Available() bool {
	return BackendName() != ""
}

// ConvertHEICToJPG converts srcPath into a JPEG at dstPath atomically, preserving capture time
// in both EXIF DateTimeOriginal and OS mtime.
func ConvertHEICToJPG(srcPath, dstPath string, quality int, preserveTime time.Time) error {
	q := ClampQuality(quality)
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.heicconv-%d.jpg", dstPath, time.Now().UnixNano())
	defer os.Remove(tmpPath)

	var convErr error
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("/usr/bin/sips",
			"-s", "format", "jpeg",
			"-s", "formatOptions", strconv.Itoa(q),
			srcPath, "--out", tmpPath,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			convErr = fmt.Errorf("sips failed: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	case "linux", "windows":
		if bin, err := exec.LookPath("heif-convert"); err == nil {
			if out, err := exec.Command(bin, "-q", strconv.Itoa(q), srcPath, tmpPath).CombinedOutput(); err != nil {
				convErr = fmt.Errorf("heif-convert failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
		} else if bin, err := exec.LookPath("magick"); err == nil {
			if out, err := exec.Command(bin, srcPath, "-quality", strconv.Itoa(q), tmpPath).CombinedOutput(); err != nil {
				convErr = fmt.Errorf("magick failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
		} else if bin, err := exec.LookPath("convert"); err == nil {
			if out, err := exec.Command(bin, srcPath, "-quality", strconv.Itoa(q), tmpPath).CombinedOutput(); err != nil {
				convErr = fmt.Errorf("convert failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
		} else {
			convErr = errors.New("no HEIC converter found (install libheif/heif-convert or ImageMagick)")
		}
	default:
		convErr = fmt.Errorf("HEIC conversion unsupported on %s", runtime.GOOS)
	}
	if convErr != nil {
		return convErr
	}

	// Verify output begins with JPEG SOI (0xFF 0xD8).
	hdr := make([]byte, 2)
	f, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	_, readErr := f.Read(hdr)
	_ = f.Close()
	if readErr != nil || hdr[0] != 0xFF || hdr[1] != 0xD8 {
		return errors.New("converted output is not a valid JPEG")
	}

	// Ensure EXIF capture date is preserved even if the system tool omitted EXIF.
	if !preserveTime.IsZero() {
		if res, err := metadata.ExtractFromFile(tmpPath, filepath.Base(dstPath), time.Time{}); err != nil || res.Source != "EXIF" {
			_ = metadata.WriteJPEGExifDateTime(tmpPath, preserveTime)
		}
	}

	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	if !preserveTime.IsZero() {
		_ = os.Chtimes(dstPath, preserveTime, preserveTime)
	}
	return nil
}
