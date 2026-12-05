package similarity

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func makeGradientImage(w, h int, variant int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			fy := float64(y) / float64(h)
			var r, g, b uint8
			switch variant {
			case 0: // Scenic diagonal sky/mountain pattern
				if fy < 0.45+0.15*fx {
					r = uint8(40 + 160*fx)
					g = uint8(90 + 110*fy)
					b = uint8(220 - 50*fx)
				} else {
					r = uint8(25 + 60*(1-fx))
					g = uint8(70 + 100*(1-fy))
					b = uint8(35 + 40*fx)
				}
			default: // Completely distinct checkerboard/inverse bands
				if (int(fx*4)+int(fy*4))%2 == 0 {
					r, g, b = 240, 230, 40
				} else {
					r, g, b = 15, 20, 60
				}
			}
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func savePNG(t *testing.T, path string, img image.Image) int64 {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	info, _ := os.Stat(path)
	return info.Size()
}

func saveJPEG(t *testing.T, path string, img image.Image, quality int) int64 {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: quality}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	info, _ := os.Stat(path)
	return info.Size()
}

func TestFindSimilarGroupsAndKeepOriginal(t *testing.T) {
	dir := t.TempDir()

	// Original high-res photo vs WeChat-style downscaled & heavily compressed JPEG copy vs distinct photo.
	origPath := filepath.Join(dir, "IMG_ORIGINAL.png")
	compPath := filepath.Join(dir, "mmexport_compressed.jpg")
	otherPath := filepath.Join(dir, "OTHER_SCENE.png")

	origSize := savePNG(t, origPath, makeGradientImage(320, 240, 0))
	compSize := saveJPEG(t, compPath, makeGradientImage(160, 120, 0), 35)
	otherSize := savePNG(t, otherPath, makeGradientImage(320, 240, 1))

	candidates := []PhotoCandidate{
		{ID: compPath, Name: "mmexport_compressed.jpg", Path: compPath, Size: compSize, TimeSource: "文件名时间", OrigExt: ".jpg"},
		{ID: origPath, Name: "IMG_ORIGINAL.png", Path: origPath, Size: origSize, TimeSource: "EXIF", OrigExt: ".png"},
		{ID: otherPath, Name: "OTHER_SCENE.png", Path: otherPath, Size: otherSize, TimeSource: "EXIF", OrigExt: ".png"},
	}

	groups, err := FindSimilarGroups(context.Background(), candidates, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("expected 1 similar group, got %d (%+v)", len(groups), groups)
	}
	g := groups[0]
	if len(g.Items) != 2 {
		t.Fatalf("expected 2 items in similar group, got %d", len(g.Items))
	}
	if g.Items[0].Photo.Candidate.Name != "IMG_ORIGINAL.png" || !g.Items[0].RecommendedKeep {
		t.Fatalf("expected IMG_ORIGINAL.png to be recommended keep, got %+v", g.Items[0])
	}
	if g.Items[1].Photo.Candidate.Name != "mmexport_compressed.jpg" || g.Items[1].RecommendedKeep {
		t.Fatalf("expected compressed copy to be marked non-keep, got %+v", g.Items[1])
	}
}

func BenchmarkCluster1000Hashes(b *testing.B) {
	hashed := make([]HashedPhoto, 1000)
	for i := range hashed {
		// Create 100 clusters of 10 near-identical hashes spread across 64-bit space.
		base := uint64(i/10) * 0x9E3779B97F4A7C15
		bitFlip := uint64(1) << uint(i%10)
		hashed[i] = HashedPhoto{
			Candidate: PhotoCandidate{ID: string(rune(i)), Name: "img.jpg", Size: int64(1000 + i)},
			Hash:      base ^ bitFlip,
			Width:     1920,
			Height:    1080,
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ClusterHashes(hashed, 4)
	}
}
