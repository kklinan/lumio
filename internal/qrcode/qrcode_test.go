package qrcode

import "testing"

func TestEncodeMatrixAndDecodeRoundTrip(t *testing.T) {
	url := "http://192.168.31.108:54321/s/9f8e7d"
	grid, err := EncodeMatrix([]byte(url))
	if err != nil {
		t.Fatal(err)
	}
	// 36-byte payload fits in Version 3 (29x29, max 53 bytes)
	if len(grid) != 29 {
		t.Fatalf("expected 29x29 Version 3 matrix, got %dx%d", len(grid), len(grid))
	}

	// Read back Format Info from Copy 1 around top-left finder to verify BCH + mask bits
	tlCoords := [15][2]int{
		{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5}, {8, 7}, {8, 8},
		{7, 8}, {5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	}
	var rawFmt int
	for i := 0; i < 15; i++ {
		rawFmt <<= 1
		if grid[tlCoords[i][0]][tlCoords[i][1]] {
			rawFmt |= 1
		}
	}
	unmaskedFmt := rawFmt ^ 0x5412
	ecLevel := (unmaskedFmt >> 13) & 0b11
	mask := (unmaskedFmt >> 10) & 0b111
	if ecLevel != 0b01 {
		t.Fatalf("expected EC Level L (01), got %02b", ecLevel)
	}

	// Unmask data modules and read back Byte Mode header + payload bytes!
	_, reserved := initFunctionPatterns(levelLSpecs[2])
	unmasked := make([][]bool, len(grid))
	for r := range grid {
		unmasked[r] = append([]bool(nil), grid[r]...)
	}
	applyMask(unmasked, reserved, mask)

	var bits []uint8
	n := len(unmasked)
	upward := true
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < n; step++ {
			r := step
			if upward {
				r = n - 1 - step
			}
			for dc := 0; dc < 2; dc++ {
				c := right - dc
				if reserved[r][c] {
					continue
				}
				if unmasked[r][c] {
					bits = append(bits, 1)
				} else {
					bits = append(bits, 0)
				}
			}
		}
		upward = !upward
	}

	readBits := func(offset, length int) int {
		v := 0
		for i := 0; i < length; i++ {
			v = (v << 1) | int(bits[offset+i])
		}
		return v
	}
	if mode := readBits(0, 4); mode != 0b0100 {
		t.Fatalf("expected Byte Mode 0100, got %04b", mode)
	}
	charCount := readBits(4, 8)
	if charCount != len(url) {
		t.Fatalf("expected charCount %d, got %d", len(url), charCount)
	}
	decoded := make([]byte, charCount)
	for i := 0; i < charCount; i++ {
		decoded[i] = byte(readBits(12+i*8, 8))
	}
	if string(decoded) != url {
		t.Fatalf("decoded %q, want %q", string(decoded), url)
	}

	img, err := RenderImage(url, 3)
	if err != nil || img.Bounds().Dx() != 35 {
		t.Fatalf("RenderImage failed: %v, bounds=%v", err, img.Bounds())
	}
}
