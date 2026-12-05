package similarity

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// PhotoCandidate describes a photo eligible for visual similarity comparison.
type PhotoCandidate struct {
	ID         string
	Name       string
	Path       string
	Size       int64
	TimeSource string
	OrigExt    string
}

// HashedPhoto attaches a 64-bit perceptual dHash and decoded image dimensions to a PhotoCandidate.
type HashedPhoto struct {
	Candidate PhotoCandidate
	Hash      uint64
	Width     int
	Height    int
}

// HammingDistance returns the number of differing bits between two 64-bit perceptual hashes.
func HammingDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

// DHashFromImage computes a 64-bit difference hash (dHash) over a 9x8 grayscale downscale of img.
func DHashFromImage(img image.Image) (uint64, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0, 0, 0
	}

	// Area-averaged grayscale downscale to 9 columns x 8 rows.
	const cols = 9
	const rows = 8
	var gray [rows][cols]uint32

	for gy := 0; gy < rows; gy++ {
		y0 := b.Min.Y + (gy*h)/rows
		y1 := b.Min.Y + ((gy+1)*h)/rows
		if y1 <= y0 {
			y1 = min(y0+1, b.Max.Y)
		}
		for gx := 0; gx < cols; gx++ {
			x0 := b.Min.X + (gx*w)/cols
			x1 := b.Min.X + ((gx+1)*w)/cols
			if x1 <= x0 {
				x1 = min(x0+1, b.Max.X)
			}
			var sum uint64
			var cnt uint64
			// Sample uniformly (stride for huge photos so 48MP images stay instant).
			stepY := max(1, (y1-y0)/8)
			stepX := max(1, (x1-x0)/8)
			for y := y0; y < y1; y += stepY {
				for x := x0; x < x1; x += stepX {
					r, g, bl, _ := img.At(x, y).RGBA()
					// Standard Rec.601 luma in 16-bit space.
					luma := (299*uint64(r) + 587*uint64(g) + 114*uint64(bl)) / 1000
					sum += luma
					cnt++
				}
			}
			if cnt > 0 {
				gray[gy][gx] = uint32(sum / cnt)
			}
		}
	}

	var hash uint64
	var bit uint
	for y := 0; y < rows; y++ {
		for x := 0; x < cols-1; x++ {
			if gray[y][x] > gray[y][x+1] {
				hash |= 1 << bit
			}
			bit++
		}
	}
	return hash, w, h
}

// ComputeFileDHash decodes a photo file and computes its 64-bit dHash and pixel dimensions.
func ComputeFileDHash(path string) (uint64, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, 0, err
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr == nil && img != nil {
		h, w, ht := DHashFromImage(img)
		return h, w, ht, nil
	}

	// Fallback for HEIC/HEIF/RAW/WebP via OS native image converter when available.
	jpgData, convErr := convertToSmallJPEG(path)
	if convErr != nil {
		return 0, 0, 0, decErr
	}
	img2, _, decErr2 := image.Decode(bytes.NewReader(jpgData))
	if decErr2 != nil {
		return 0, 0, 0, decErr2
	}
	h, w, ht := DHashFromImage(img2)
	return h, w, ht, nil
}

func convertToSmallJPEG(path string) ([]byte, error) {
	ext := strings.ToLower(filepath.Ext(path))
	tmpDir, err := os.MkdirTemp("", "lumio-phash-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "thumb.jpg")

	switch runtime.GOOS {
	case "darwin":
		if err := exec.Command("/usr/bin/sips", "-s", "format", "jpeg", "-Z", "256", path, "--out", outPath).Run(); err == nil {
			return os.ReadFile(outPath)
		}
	case "linux":
		if ext == ".heic" || ext == ".heif" || ext == ".avif" {
			if bin, err := exec.LookPath("heif-convert"); err == nil {
				if exec.Command(bin, "-q", "75", path, outPath).Run() == nil {
					return os.ReadFile(outPath)
				}
			}
		}
		for _, binName := range []string{"magick", "convert"} {
			if bin, err := exec.LookPath(binName); err == nil {
				if exec.Command(bin, path+"[0]", "-thumbnail", "256x256>", outPath).Run() == nil {
					return os.ReadFile(outPath)
				}
			}
		}
	}
	return nil, fmt.Errorf("unsupported image format for perceptual hash: %s", ext)
}

// ComputeHashes computes perceptual dHashes concurrently across candidates.
func ComputeHashes(
	ctx context.Context,
	candidates []PhotoCandidate,
	workers int,
	onProgress func(done, total int, currentName string),
) ([]HashedPhoto, error) {
	total := len(candidates)
	if total == 0 {
		return nil, nil
	}
	if workers <= 0 {
		workers = max(2, min(runtime.NumCPU(), 8))
	}

	results := make([]HashedPhoto, total)
	valid := make([]bool, total)
	jobs := make(chan int, min(total, workers*4))
	var completed atomic.Int64
	var wg sync.WaitGroup

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				c := candidates[idx]
				h, width, height, err := ComputeFileDHash(c.Path)
				if err == nil && width > 0 && height > 0 {
					results[idx] = HashedPhoto{
						Candidate: c,
						Hash:      h,
						Width:     width,
						Height:    height,
					}
					valid[idx] = true
				}
				done := int(completed.Add(1))
				if onProgress != nil && (done%5 == 0 || done == total) {
					onProgress(done, total, c.Name)
				}
			}
		}()
	}

	for i := 0; i < total; i++ {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	out := make([]HashedPhoto, 0, total)
	for i := 0; i < total; i++ {
		if valid[i] {
			out = append(out, results[i])
		}
	}
	return out, nil
}
