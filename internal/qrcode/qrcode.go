package qrcode

import (
	"errors"
	"image"
	"image/color"
)

// spec defines single-block ISO/IEC 18004 QR Code parameters for Error Correction Level L (Versions 1..5).
type versionSpec struct {
	version       int
	size          int
	dataCodewords int
	ecCodewords   int
	alignCoord    int // 0 for V1, otherwise single alignment center at (alignCoord, alignCoord)
}

var levelLSpecs = []versionSpec{
	{version: 1, size: 21, dataCodewords: 19, ecCodewords: 7, alignCoord: 0},
	{version: 2, size: 25, dataCodewords: 34, ecCodewords: 10, alignCoord: 18},
	{version: 3, size: 29, dataCodewords: 55, ecCodewords: 15, alignCoord: 22},
	{version: 4, size: 33, dataCodewords: 80, ecCodewords: 20, alignCoord: 26},
	{version: 5, size: 37, dataCodewords: 108, ecCodewords: 26, alignCoord: 30},
}

// RenderImage encodes text (up to 106 UTF-8 bytes) as a sharp 1-pixel-per-module *image.RGBA
// suitable for GPU pixelated scaling via ui.NewBitmap(img).Pixelated().
func RenderImage(text string, quietZone int) (*image.RGBA, error) {
	matrix, err := EncodeMatrix([]byte(text))
	if err != nil {
		return nil, err
	}
	if quietZone < 2 {
		quietZone = 3
	}
	n := len(matrix)
	total := n + quietZone*2
	img := image.NewRGBA(image.Rect(0, 0, total, total))

	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 17, G: 24, B: 39, A: 255}

	for y := 0; y < total; y++ {
		for x := 0; x < total; x++ {
			img.SetRGBA(x, y, white)
		}
	}
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if matrix[r][c] {
				img.SetRGBA(c+quietZone, r+quietZone, black)
			}
		}
	}
	return img, nil
}

// EncodeMatrix produces a boolean module grid (true = dark module) per ISO/IEC 18004 Byte Mode (Level L).
func EncodeMatrix(payload []byte) ([][]bool, error) {
	if len(payload) == 0 {
		return nil, errors.New("qrcode: empty payload")
	}
	var spec versionSpec
	for _, s := range levelLSpecs {
		// Byte mode overhead in V1..V9: 4-bit mode + 8-bit length = 12 bits (2 bytes ceil when >= 4 terminator bits considered; exact capacity is dataCodewords - 2).
		if len(payload) <= s.dataCodewords-2 {
			spec = s
			break
		}
	}
	if spec.version == 0 {
		return nil, errors.New("qrcode: payload exceeds 106 bytes")
	}

	dataCW := encodeByteModeCodewords(payload, spec.dataCodewords)
	ecCW := reedSolomonEC(dataCW, spec.ecCodewords)
	allCW := append(dataCW, ecCW...)

	bestScore := int(1e9)
	var bestGrid [][]bool

	for mask := 0; mask < 8; mask++ {
		grid, reserved := initFunctionPatterns(spec)
		placeCodewords(grid, reserved, allCW)
		applyMask(grid, reserved, mask)
		writeFormatBits(grid, mask)
		score := penaltyScore(grid)
		if score < bestScore {
			bestScore = score
			bestGrid = grid
		}
	}
	return bestGrid, nil
}

func encodeByteModeCodewords(payload []byte, totalDataCW int) []byte {
	bits := make([]uint8, 0, totalDataCW*8)
	appendBits := func(val int, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, uint8((val>>i)&1))
		}
	}
	// Mode indicator for Byte Mode = 0100
	appendBits(0b0100, 4)
	// Character count indicator (8 bits for V1..V9)
	appendBits(len(payload), 8)
	for _, b := range payload {
		appendBits(int(b), 8)
	}
	// Terminator up to 4 zero bits
	maxBits := totalDataCW * 8
	for i := 0; i < 4 && len(bits) < maxBits; i++ {
		bits = append(bits, 0)
	}
	// Pad to byte boundary
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}

	out := make([]byte, 0, totalDataCW)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			b = (b << 1) | bits[i+j]
		}
		out = append(out, b)
	}
	padBytes := [2]byte{0xEC, 0x11}
	for idx := 0; len(out) < totalDataCW; idx++ {
		out = append(out, padBytes[idx%2])
	}
	return out
}

var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x >= 256 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func reedSolomonEC(data []byte, ecLen int) []byte {
	// Build generator polynomial of degree ecLen: prod_{i=0..ecLen-1} (x - alpha^i)
	gen := []byte{1}
	for i := 0; i < ecLen; i++ {
		next := make([]byte, len(gen)+1)
		root := gfExp[i]
		for j, coef := range gen {
			next[j] ^= coef
			next[j+1] ^= gfMul(coef, root)
		}
		gen = next
	}

	rem := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		if factor != 0 {
			for j := 0; j < ecLen; j++ {
				rem[j] ^= gfMul(gen[j+1], factor)
			}
		}
	}
	return rem
}

func initFunctionPatterns(spec versionSpec) ([][]bool, [][]bool) {
	n := spec.size
	grid := make([][]bool, n)
	res := make([][]bool, n)
	for i := 0; i < n; i++ {
		grid[i] = make([]bool, n)
		res[i] = make([]bool, n)
	}

	setModule := func(r, c int, dark bool) {
		if r >= 0 && r < n && c >= 0 && c < n {
			grid[r][c] = dark
			res[r][c] = true
		}
	}

	// 3 Finder patterns + 1-module white separators
	placeFinder := func(topR, leftC int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				r, c := topR+dr, leftC+dc
				if r < 0 || r >= n || c < 0 || c >= n {
					continue
				}
				inOuter := dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6
				onBorder := dr == 0 || dr == 6 || dc == 0 || dc == 6
				inCore := dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4
				setModule(r, c, inOuter && (onBorder || inCore))
			}
		}
	}
	placeFinder(0, 0)
	placeFinder(0, n-7)
	placeFinder(n-7, 0)

	// Alignment pattern (5x5) for V2..V5
	if spec.alignCoord > 0 {
		cr, cc := spec.alignCoord, spec.alignCoord
		for dr := -2; dr <= 2; dr++ {
			for dc := -2; dc <= 2; dc++ {
				dark := dr == -2 || dr == 2 || dc == -2 || dc == 2 || (dr == 0 && dc == 0)
				setModule(cr+dr, cc+dc, dark)
			}
		}
	}

	// Timing patterns along row 6 and col 6
	for i := 8; i < n-8; i++ {
		if !res[6][i] {
			setModule(6, i, i%2 == 0)
		}
		if !res[i][6] {
			setModule(i, 6, i%2 == 0)
		}
	}

	// Dark module at (4*version + 9, 8) == (n - 8, 8)
	setModule(n-8, 8, true)

	// Reserve Format Information modules around finders
	for i := 0; i <= 8; i++ {
		if i != 6 {
			res[8][i] = true
			res[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		res[8][n-1-i] = true
	}
	for i := 0; i < 7; i++ {
		res[n-1-i][8] = true
	}

	return grid, res
}

func placeCodewords(grid [][]bool, reserved [][]bool, codewords []byte) {
	n := len(grid)
	bitIdx := 0
	totalBits := len(codewords) * 8

	upward := true
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5 // skip vertical timing column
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
				var dark bool
				if bitIdx < totalBits {
					b := codewords[bitIdx/8]
					shift := 7 - (bitIdx % 8)
					dark = ((b >> shift) & 1) == 1
					bitIdx++
				}
				grid[r][c] = dark
			}
		}
		upward = !upward
	}
}

func applyMask(grid [][]bool, reserved [][]bool, mask int) {
	n := len(grid)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if reserved[r][c] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (r+c)%2 == 0
			case 1:
				invert = r%2 == 0
			case 2:
				invert = c%3 == 0
			case 3:
				invert = (r+c)%3 == 0
			case 4:
				invert = (r/2+c/3)%2 == 0
			case 5:
				invert = (r*c)%2+(r*c)%3 == 0
			case 6:
				invert = ((r*c)%2+(r*c)%3)%2 == 0
			case 7:
				invert = ((r+c)%2+(r*c)%3)%2 == 0
			}
			if invert {
				grid[r][c] = !grid[r][c]
			}
		}
	}
}

func writeFormatBits(grid [][]bool, mask int) {
	n := len(grid)
	// Level L indicator = 01
	data5 := (0b01 << 3) | (mask & 0b111)
	rem := data5 << 10
	for i := 14; i >= 10; i-- {
		if (rem>>i)&1 != 0 {
			rem ^= 0x537 << (i - 10)
		}
	}
	bits15 := ((data5 << 10) | rem) ^ 0x5412

	bit := func(idx int) bool {
		return ((bits15 >> idx) & 1) == 1
	}

	// Copy 1: around top-left finder
	tlCoords := [15][2]int{
		{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5}, {8, 7}, {8, 8},
		{7, 8}, {5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	}
	for i := 0; i < 15; i++ {
		// MSB (bit 14) goes to (8,0), ..., LSB (bit 0) goes to (0,8)
		r, c := tlCoords[i][0], tlCoords[i][1]
		grid[r][c] = bit(14 - i)
	}

	// Copy 2: bottom-left & top-right
	for i := 0; i < 7; i++ {
		grid[n-1-i][8] = bit(14 - i)
	}
	for i := 7; i < 15; i++ {
		grid[8][n-15+i] = bit(14 - i)
	}
}

func penaltyScore(grid [][]bool) int {
	n := len(grid)
	score := 0

	// Rule 1: >= 5 consecutive same-color modules in row or col
	for r := 0; r < n; r++ {
		run := 1
		for c := 1; c < n; c++ {
			if grid[r][c] == grid[r][c-1] {
				run++
			} else {
				if run >= 5 {
					score += 3 + (run - 5)
				}
				run = 1
			}
		}
		if run >= 5 {
			score += 3 + (run - 5)
		}
	}
	for c := 0; c < n; c++ {
		run := 1
		for r := 1; r < n; r++ {
			if grid[r][c] == grid[r-1][c] {
				run++
			} else {
				if run >= 5 {
					score += 3 + (run - 5)
				}
				run = 1
			}
		}
		if run >= 5 {
			score += 3 + (run - 5)
		}
	}

	// Rule 2: 2x2 blocks of same color
	for r := 0; r < n-1; r++ {
		for c := 0; c < n-1; c++ {
			v := grid[r][c]
			if grid[r][c+1] == v && grid[r+1][c] == v && grid[r+1][c+1] == v {
				score += 3
			}
		}
	}
	return score
}
