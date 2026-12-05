package converter

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"lumio/internal/metadata"
)

func TestClampQualityAndExtensionCheck(t *testing.T) {
	if !IsHEICExtension(".HEIC") || !IsHEICExtension("IMG_001.heif") || IsHEICExtension("IMG_001.jpg") {
		t.Fatalf("IsHEICExtension check failed")
	}
	if ClampQuality(0) != DefaultJPEGQuality || ClampQuality(10) != 50 || ClampQuality(150) != 100 || ClampQuality(88) != 88 {
		t.Fatalf("ClampQuality check failed")
	}
}

func TestConvertHEICToJPGOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" || !Available() {
		t.Skip("macOS sips not available")
	}
	dir := t.TempDir()

	// Create a valid PNG and convert it to a real HEIC using macOS sips, then test ConvertHEICToJPG!
	pngPath := filepath.Join(dir, "seed.png")
	im := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			im.Set(x, y, color.RGBA{R: 120, G: 180, B: 240, A: 255})
		}
	}
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, im)
	f.Close()

	heicPath := filepath.Join(dir, "sample.heic")
	if out, err := exec.Command("/usr/bin/sips", "-s", "format", "heic", pngPath, "--out", heicPath).CombinedOutput(); err != nil {
		t.Skipf("sips cannot encode heic in this environment: %v (%s)", err, string(out))
	}

	jpgPath := filepath.Join(dir, "out.jpg")
	wantTime := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
	if err := ConvertHEICToJPG(heicPath, jpgPath, 90, wantTime); err != nil {
		t.Fatalf("ConvertHEICToJPG failed: %v", err)
	}

	res, err := metadata.ExtractFromFile(jpgPath, "out.jpg", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "EXIF" || !res.CaptureTime.Equal(wantTime) {
		t.Fatalf("expected EXIF time %v preserved after HEIC->JPG, got %+v", wantTime, res)
	}
}
