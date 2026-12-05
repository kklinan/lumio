package metadata

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// ExtractJPEGDate extracts the capture timestamp from a JPEG stream's EXIF or XMP segments.
func ExtractJPEGDate(r io.ReadSeeker) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractJPEGInfo(r)
	return t, src, ok
}

// ExtractJPEGInfo extracts capture timestamp and camera Make/Model from JPEG EXIF or XMP segments.
func ExtractJPEGInfo(r io.ReadSeeker) (time.Time, string, string, string, bool) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return time.Time{}, "", "", "", false
	}
	if header[0] != 0xFF || header[1] != 0xD8 {
		return time.Time{}, "", "", "", false
	}

	var xmpFallback time.Time
	var camMake, camModel string
	var buf [2]byte
	for i := 0; i < 256; i++ {
		if _, err := io.ReadFull(r, buf[:1]); err != nil {
			break
		}
		if buf[0] != 0xFF {
			continue
		}
		// Skip any padding 0xFF bytes.
		marker := byte(0xFF)
		for marker == 0xFF {
			if _, err := io.ReadFull(r, buf[:1]); err != nil {
				t, src, ok := returnFallback(xmpFallback, "JPEG XMP")
				return t, src, camMake, camModel, ok
			}
			marker = buf[0]
		}
		// SOS (Start of Scan) or EOI (End of Image) ends metadata headers.
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		// Standalone markers without length.
		if marker == 0x00 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			continue
		}

		if _, err := io.ReadFull(r, buf[:2]); err != nil {
			break
		}
		segLen := int(binary.BigEndian.Uint16(buf[:2]))
		if segLen < 2 {
			break
		}
		payloadLen := int64(segLen - 2)

		if marker == 0xE1 && payloadLen >= 6 && payloadLen <= 8*1024*1024 {
			data := make([]byte, payloadLen)
			if _, err := io.ReadFull(r, data); err != nil {
				break
			}
			if bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
				t, mk, md, ok := ParseTIFFMeta(data[6:])
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "EXIF", camMake, camModel, true
				}
			} else if xmpFallback.IsZero() && bytes.HasPrefix(data, []byte("http://ns.adobe.com/xap/1.0/\x00")) {
				if t, ok := parseXMPDate(data[29:]); ok {
					xmpFallback = t
				}
			}
			continue
		}

		if _, err := r.Seek(payloadLen, io.SeekCurrent); err != nil {
			break
		}
	}
	t, src, ok := returnFallback(xmpFallback, "JPEG XMP")
	return t, src, camMake, camModel, ok
}

// ExtractPNGDate extracts the capture timestamp from PNG eXIf, iTXt/tEXt, or tIME chunks.
func ExtractPNGDate(r io.ReadSeeker) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractPNGInfo(r)
	return t, src, ok
}

// ExtractPNGInfo extracts capture timestamp and camera Make/Model from PNG chunks.
func ExtractPNGInfo(r io.ReadSeeker) (time.Time, string, string, string, bool) {
	var sig [8]byte
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return time.Time{}, "", "", "", false
	}
	if string(sig[:]) != "\x89PNG\r\n\x1a\n" {
		return time.Time{}, "", "", "", false
	}

	var fallback time.Time
	var fallbackSrc string
	var camMake, camModel string
	var hdr [8]byte
	for i := 0; i < 512; i++ {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			break
		}
		chunkLen := int64(binary.BigEndian.Uint32(hdr[:4]))
		chunkType := string(hdr[4:8])
		if chunkType == "IEND" || chunkLen < 0 {
			break
		}

		if (chunkType == "eXIf" || chunkType == "tIME" || chunkType == "tEXt" || chunkType == "iTXt") && chunkLen <= 4*1024*1024 {
			data := make([]byte, chunkLen)
			if _, err := io.ReadFull(r, data); err != nil {
				break
			}
			_, _ = r.Seek(4, io.SeekCurrent) // skip CRC

			switch chunkType {
			case "eXIf":
				tiff := data
				if bytes.HasPrefix(tiff, []byte("Exif\x00\x00")) {
					tiff = tiff[6:]
				}
				t, mk, md, ok := ParseTIFFMeta(tiff)
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "PNG EXIF", camMake, camModel, true
				}
			case "tIME":
				if len(data) == 7 && fallback.IsZero() {
					year := int(binary.BigEndian.Uint16(data[0:2]))
					month := time.Month(data[2])
					day := int(data[3])
					hour := int(data[4])
					min := int(data[5])
					sec := int(data[6])
					if isValidYear(year) && month >= 1 && month <= 12 && day >= 1 && day <= 31 {
						fallback = time.Date(year, month, day, hour, min, sec, 0, time.UTC).In(time.Local)
						fallbackSrc = "PNG tIME"
					}
				}
			case "tEXt", "iTXt":
				if fallback.IsZero() {
					if t, ok := parsePNGTextDate(data); ok {
						fallback = t
						fallbackSrc = "PNG Text"
					}
				}
			}
			continue
		}

		if _, err := r.Seek(chunkLen+4, io.SeekCurrent); err != nil {
			break
		}
	}
	t, src, ok := returnFallback(fallback, fallbackSrc)
	return t, src, camMake, camModel, ok
}

// ExtractWebPDate extracts the capture timestamp from a WebP RIFF container's EXIF or XMP chunk.
func ExtractWebPDate(r io.ReadSeeker) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractWebPInfo(r)
	return t, src, ok
}

// ExtractWebPInfo extracts capture timestamp and camera Make/Model from a WebP container.
func ExtractWebPInfo(r io.ReadSeeker) (time.Time, string, string, string, bool) {
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return time.Time{}, "", "", "", false
	}
	if string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WEBP" {
		return time.Time{}, "", "", "", false
	}

	var xmpFallback time.Time
	var camMake, camModel string
	var ch [8]byte
	for i := 0; i < 128; i++ {
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			break
		}
		fourCC := string(ch[0:4])
		size := int64(binary.LittleEndian.Uint32(ch[4:8]))
		padded := size
		if padded%2 == 1 {
			padded++
		}

		if (fourCC == "EXIF" || fourCC == "XMP ") && size > 0 && size <= 8*1024*1024 {
			data := make([]byte, size)
			if _, err := io.ReadFull(r, data); err != nil {
				break
			}
			if padded > size {
				_, _ = r.Seek(1, io.SeekCurrent)
			}
			if fourCC == "EXIF" {
				tiff := data
				if bytes.HasPrefix(tiff, []byte("Exif\x00\x00")) {
					tiff = tiff[6:]
				}
				t, mk, md, ok := ParseTIFFMeta(tiff)
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "WebP EXIF", camMake, camModel, true
				}
			} else if xmpFallback.IsZero() {
				if t, ok := parseXMPDate(data); ok {
					xmpFallback = t
				}
			}
			continue
		}

		if _, err := r.Seek(padded, io.SeekCurrent); err != nil {
			break
		}
	}
	t, src, ok := returnFallback(xmpFallback, "WebP XMP")
	return t, src, camMake, camModel, ok
}

// ExtractTIFFStreamDate reads up to 4MB from a TIFF/DNG/RAW file to extract EXIF timestamps.
func ExtractTIFFStreamDate(r io.ReadSeeker) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractTIFFStreamInfo(r)
	return t, src, ok
}

// ExtractTIFFStreamInfo reads up to 4MB from TIFF/DNG/RAW to extract date and camera Make/Model.
func ExtractTIFFStreamInfo(r io.ReadSeeker) (time.Time, string, string, string, bool) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return time.Time{}, "", "", "", false
	}
	buf, err := io.ReadAll(io.LimitReader(r, 4*1024*1024))
	if err != nil || len(buf) < 8 {
		return time.Time{}, "", "", "", false
	}
	t, mk, md, ok := ParseTIFFMeta(buf)
	if ok {
		return t, "TIFF/RAW EXIF", mk, md, true
	}
	return time.Time{}, "", mk, md, false
}

// ParseTIFFDate parses a raw TIFF header ("II*\0" or "MM\0*") and extracts EXIF capture dates.
func ParseTIFFDate(data []byte) (time.Time, bool) {
	t, _, _, ok := ParseTIFFMeta(data)
	return t, ok
}

// ParseTIFFMeta parses a raw TIFF header and extracts EXIF capture dates plus Make/Model.
func ParseTIFFMeta(data []byte) (time.Time, string, string, bool) {
	if len(data) < 8 {
		return time.Time{}, "", "", false
	}
	var bo binary.ByteOrder
	switch string(data[0:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return time.Time{}, "", "", false
	}
	magic := bo.Uint16(data[2:4])
	if magic != 0x002A && magic != 0x0055 { // 0x0055 is Panasonic RW2
		return time.Time{}, "", "", false
	}

	ifd0Offset := int(bo.Uint32(data[4:8]))
	var (
		dateOrig, dateDig, dateMod       string
		offsetOrig, offsetDig, offsetMod string
		subSecOrig, subSecDig, subSecMod string
		camMake, camModel                string
		exifIFDOffset                    int
	)

	readIFD := func(offset int, isExifSub bool) {
		if offset < 0 || offset+2 > len(data) {
			return
		}
		count := int(bo.Uint16(data[offset : offset+2]))
		if count <= 0 || count > 4096 {
			return
		}
		pos := offset + 2
		for i := 0; i < count && pos+12 <= len(data); i, pos = i+1, pos+12 {
			tag := bo.Uint16(data[pos : pos+2])
			typ := bo.Uint16(data[pos+2 : pos+4])
			num := int(bo.Uint32(data[pos+4 : pos+8]))
			valBytes := data[pos+8 : pos+12]

			switch tag {
			case 0x010F: // Make
				if !isExifSub && camMake == "" {
					camMake = readTIFFASCII(data, bo, typ, num, valBytes)
				}
			case 0x0110: // Model
				if !isExifSub && camModel == "" {
					camModel = readTIFFASCII(data, bo, typ, num, valBytes)
				}
			case 0x8769: // ExifIFDPointer
				if !isExifSub && (typ == 4 || typ == 3) {
					if typ == 4 {
						exifIFDOffset = int(bo.Uint32(valBytes))
					} else {
						exifIFDOffset = int(bo.Uint16(valBytes[:2]))
					}
				}
			case 0x0132: // DateTime
				dateMod = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9003: // DateTimeOriginal
				dateOrig = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9004: // DateTimeDigitized
				dateDig = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9010: // OffsetTime
				offsetMod = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9011: // OffsetTimeOriginal
				offsetOrig = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9012: // OffsetTimeDigitized
				offsetDig = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9290: // SubSecTime
				subSecMod = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9291: // SubSecTimeOriginal
				subSecOrig = readTIFFASCII(data, bo, typ, num, valBytes)
			case 0x9292: // SubSecTimeDigitized
				subSecDig = readTIFFASCII(data, bo, typ, num, valBytes)
			}
		}
	}

	readIFD(ifd0Offset, false)
	if exifIFDOffset > 0 {
		readIFD(exifIFDOffset, true)
	}

	candidates := []struct {
		dt, tz, sub string
	}{
		{dateOrig, firstNonEmpty(offsetOrig, offsetMod), firstNonEmpty(subSecOrig, subSecMod)},
		{dateDig, firstNonEmpty(offsetDig, offsetOrig, offsetMod), firstNonEmpty(subSecDig, subSecMod)},
		{dateMod, firstNonEmpty(offsetMod, offsetOrig), subSecMod},
	}

	for _, c := range candidates {
		if t, ok := parseExifDateString(c.dt, c.tz, c.sub); ok {
			return t, camMake, camModel, true
		}
	}
	return time.Time{}, camMake, camModel, false
}

func readTIFFASCII(data []byte, bo binary.ByteOrder, typ uint16, count int, valBytes []byte) string {
	// ASCII (2) or UNDEFINED (7) or BYTE (1)
	if typ != 2 && typ != 7 && typ != 1 {
		return ""
	}
	if count <= 0 || count > 256 {
		return ""
	}
	var raw []byte
	if count <= 4 {
		raw = valBytes[:count]
	} else {
		off := int(bo.Uint32(valBytes))
		if off < 0 || off+count > len(data) {
			return ""
		}
		raw = data[off : off+count]
	}
	raw = bytes.TrimRight(raw, "\x00 ")
	return strings.TrimSpace(string(raw))
}

func parseExifDateString(dtStr, tzStr, subSec string) (time.Time, bool) {
	dtStr = strings.TrimSpace(dtStr)
	if len(dtStr) < 19 {
		return time.Time{}, false
	}
	if strings.HasPrefix(dtStr, "0000") || strings.HasPrefix(dtStr, "    ") {
		return time.Time{}, false
	}

	// Normalize "2026:11:26 09:41:01" or "2026-11-26T09:41:01"
	norm := dtStr
	if len(norm) >= 19 && norm[4] == ':' && norm[7] == ':' {
		norm = norm[0:4] + "-" + norm[5:7] + "-" + norm[8:]
	}
	norm = strings.Replace(norm, "T", " ", 1)

	// Check if dtStr itself contains timezone suffix beyond byte 19
	if tzStr == "" && len(norm) > 19 {
		rest := strings.TrimSpace(norm[19:])
		if strings.HasPrefix(rest, "+") || strings.HasPrefix(rest, "-") || rest == "Z" {
			tzStr = rest
		}
	}
	if len(norm) > 19 {
		norm = norm[:19]
	}

	loc := time.Local
	if parsedLoc, ok := parseOffsetZone(tzStr); ok {
		loc = parsedLoc
	}

	t, err := time.ParseInLocation("2006-01-02 15:04:05", norm, loc)
	if err != nil || !isValidYear(t.Year()) {
		return time.Time{}, false
	}

	if ns := parseSubSeconds(subSec); ns > 0 {
		t = t.Add(time.Duration(ns))
	}
	return t.In(time.Local), true
}

func parseOffsetZone(tz string) (*time.Location, bool) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return nil, false
	}
	if tz == "Z" || tz == "UTC" {
		return time.UTC, true
	}
	// Formats: "+08:00", "-05:00", "+0800"
	clean := strings.ReplaceAll(tz, ":", "")
	if len(clean) != 5 || (clean[0] != '+' && clean[0] != '-') {
		return nil, false
	}
	sign := 1
	if clean[0] == '-' {
		sign = -1
	}
	hh, err1 := strconv.Atoi(clean[1:3])
	mm, err2 := strconv.Atoi(clean[3:5])
	if err1 != nil || err2 != nil || hh > 14 || mm > 59 {
		return nil, false
	}
	return time.FixedZone(fmt.Sprintf("UTC%s", tz), sign*(hh*3600+mm*60)), true
}

func parseSubSeconds(sub string) int {
	sub = strings.TrimSpace(sub)
	if sub == "" {
		return 0
	}
	// Take digits only up to 9 places.
	var digits []byte
	for i := 0; i < len(sub) && len(digits) < 9; i++ {
		if sub[i] >= '0' && sub[i] <= '9' {
			digits = append(digits, sub[i])
		} else {
			break
		}
	}
	if len(digits) == 0 {
		return 0
	}
	for len(digits) < 9 {
		digits = append(digits, '0')
	}
	ns, err := strconv.Atoi(string(digits))
	if err != nil || ns < 0 {
		return 0
	}
	return ns
}

func parseXMPDate(data []byte) (time.Time, bool) {
	s := string(data)
	keys := []string{"DateTimeOriginal", "DateCreated", "CreateDate"}
	for _, k := range keys {
		idx := strings.Index(s, k)
		if idx < 0 {
			continue
		}
		window := s[idx:]
		if len(window) > 128 {
			window = window[:128]
		}
		// Match >VALUE< or ="VALUE"
		for _, sep := range []struct{ open, close string }{{`="`, `"`}, {`='`, `'`}, {`>`, `<`}} {
			o := strings.Index(window, sep.open)
			if o < 0 {
				continue
			}
			rest := window[o+len(sep.open):]
			cl := strings.Index(rest, sep.close)
			if cl <= 0 {
				continue
			}
			val := strings.TrimSpace(rest[:cl])
			if t, ok := parseFlexibleISODate(val); ok {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func parsePNGTextDate(data []byte) (time.Time, bool) {
	if bytes.Contains(data, []byte("xmp")) || bytes.Contains(data, []byte("XMP")) {
		if t, ok := parseXMPDate(data); ok {
			return t, true
		}
	}
	nul := bytes.IndexByte(data, 0)
	if nul <= 0 || nul+1 >= len(data) {
		return time.Time{}, false
	}
	key := strings.ToLower(strings.TrimSpace(string(data[:nul])))
	if key != "creation time" && key != "date:create" {
		return time.Time{}, false
	}
	val := strings.TrimSpace(string(bytes.TrimLeft(data[nul+1:], "\x00")))
	return parseFlexibleISODate(val)
}

func parseFlexibleISODate(val string) (time.Time, bool) {
	val = strings.TrimSpace(val)
	if val == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05-0700",
		"2006-01-02 15:04:05-0700",
		"2006-01-02 15:04:05 -0700",
		time.RFC1123Z,
		time.RFC1123,
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, val); err == nil && isValidYear(t.Year()) {
			return t.In(time.Local), true
		}
	}
	localLayouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006:01:02 15:04:05",
	}
	for _, l := range localLayouts {
		if t, err := time.ParseInLocation(l, val, time.Local); err == nil && isValidYear(t.Year()) {
			return t, true
		}
	}
	return time.Time{}, false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func isValidYear(y int) bool {
	return y >= 1980 && y <= 2100
}

func returnFallback(t time.Time, src string) (time.Time, string, bool) {
	if !t.IsZero() {
		return t, src, true
	}
	return time.Time{}, "", false
}
