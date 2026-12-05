package metadata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteJPEGExifDateTime updates DateTimeOriginal / DateTimeDigitized / DateTime inside a JPEG file
// without re-encoding image pixels. If the JPEG has no EXIF APP1 segment, a minimal valid EXIF
// segment is inserted right after the SOI marker while keeping all other segments intact.
func WriteJPEGExifDateTime(path string, newTime time.Time) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".jpg" && ext != ".jpeg" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return errors.New("not a valid JPEG file")
	}

	dateBytes := []byte(newTime.In(time.Local).Format("2006:01:02 15:04:05") + "\x00") // 20 bytes
	patched, ok := patchExistingJPEGExif(data, dateBytes)
	var out []byte
	if ok {
		out = patched
	} else {
		// Insert a fresh minimal APP1 EXIF segment right after SOI (FF D8).
		app1 := buildMinimalExifAPP1(dateBytes)
		out = make([]byte, 0, len(data)+len(app1))
		out = append(out, data[:2]...)
		out = append(out, app1...)
		out = append(out, data[2:]...)
	}

	tmp := fmt.Sprintf("%s.exif-%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Chtimes(path, newTime, newTime)
	return nil
}

func patchExistingJPEGExif(orig []byte, dateBytes []byte) ([]byte, bool) {
	pos := 2
	for pos+4 <= len(orig) {
		if orig[pos] != 0xFF {
			break
		}
		for pos < len(orig) && orig[pos] == 0xFF {
			pos++
		}
		if pos >= len(orig) {
			break
		}
		marker := orig[pos]
		pos++
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(orig) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(orig[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(orig) {
			break
		}
		segStart := pos + 2
		segEnd := pos + segLen
		if marker == 0xE1 && segEnd-segStart >= 14 && bytes.Equal(orig[segStart:segStart+6], []byte("Exif\x00\x00")) {
			tiffStart := segStart + 6
			buf := make([]byte, len(orig))
			copy(buf, orig)
			if patchTIFFDateTimeInPlace(buf[tiffStart:segEnd], dateBytes) {
				return buf, true
			}
			return nil, false
		}
		pos = segEnd
	}
	return nil, false
}

func patchTIFFDateTimeInPlace(tiff []byte, dateBytes []byte) bool {
	if len(tiff) < 8 {
		return false
	}
	var bo binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return false
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return false
	}
	ifd0Off := int(bo.Uint32(tiff[4:8]))
	patchedOrig := false

	var exifSubOff int
	if patchIFDDateTags(tiff, bo, ifd0Off, dateBytes, &exifSubOff, false) {
		patchedOrig = true
	}
	if exifSubOff > 0 {
		if patchIFDDateTags(tiff, bo, exifSubOff, dateBytes, nil, true) {
			patchedOrig = true
		}
	}
	return patchedOrig
}

func patchIFDDateTags(tiff []byte, bo binary.ByteOrder, ifdOff int, dateBytes []byte, exifSubOut *int, isExifSub bool) bool {
	if ifdOff < 0 || ifdOff+2 > len(tiff) {
		return false
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	patched := false
	for i := 0; i < count; i++ {
		ent := ifdOff + 2 + i*12
		if ent+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[ent : ent+2])
		typ := bo.Uint16(tiff[ent+2 : ent+4])
		cnt := int(bo.Uint32(tiff[ent+4 : ent+8]))
		valOff := int(bo.Uint32(tiff[ent+8 : ent+12]))

		if !isExifSub && tag == 0x8769 && exifSubOut != nil {
			*exifSubOut = valOff
			continue
		}
		isDateTag := (isExifSub && (tag == 0x9003 || tag == 0x9004)) || (!isExifSub && tag == 0x0132)
		if isDateTag && typ == 2 && cnt >= 20 && valOff >= 0 && valOff+20 <= len(tiff) {
			copy(tiff[valOff:valOff+20], dateBytes)
			if isExifSub || tag == 0x0132 {
				patched = true
			}
		}
	}
	return patched
}

func buildMinimalExifAPP1(dateBytes []byte) []byte {
	// Little-endian TIFF layout:
	// [0..7]   Header ("II", 0x002A, offset=8)
	// [8..9]   IFD0 count = 2
	// [10..21] Tag 0x0132 (DateTime), ASCII(2), count=20, offset=72
	// [22..33] Tag 0x8769 (ExifIFDPointer), LONG(4), count=1, val=38
	// [34..37] Next IFD = 0
	// [38..39] ExifIFD count = 2
	// [40..51] Tag 0x9003 (DateTimeOriginal), ASCII(2), count=20, offset=72
	// [52..63] Tag 0x9004 (DateTimeDigitized), ASCII(2), count=20, offset=72
	// [64..67] Next IFD = 0
	// [72..91] "YYYY:MM:DD HH:MM:SS\x00"
	tiff := make([]byte, 92)
	copy(tiff[0:2], "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 0x002A)
	binary.LittleEndian.PutUint32(tiff[4:8], 8)

	// IFD0
	binary.LittleEndian.PutUint16(tiff[8:10], 2)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x0132)
	binary.LittleEndian.PutUint16(tiff[12:14], 2)
	binary.LittleEndian.PutUint32(tiff[14:18], 20)
	binary.LittleEndian.PutUint32(tiff[18:22], 72)

	binary.LittleEndian.PutUint16(tiff[22:24], 0x8769)
	binary.LittleEndian.PutUint16(tiff[24:26], 4)
	binary.LittleEndian.PutUint32(tiff[26:30], 1)
	binary.LittleEndian.PutUint32(tiff[30:34], 38)

	// Exif SubIFD
	binary.LittleEndian.PutUint16(tiff[38:40], 2)
	binary.LittleEndian.PutUint16(tiff[40:42], 0x9003)
	binary.LittleEndian.PutUint16(tiff[42:44], 2)
	binary.LittleEndian.PutUint32(tiff[44:48], 20)
	binary.LittleEndian.PutUint32(tiff[48:52], 72)

	binary.LittleEndian.PutUint16(tiff[52:54], 0x9004)
	binary.LittleEndian.PutUint16(tiff[54:56], 2)
	binary.LittleEndian.PutUint32(tiff[56:60], 20)
	binary.LittleEndian.PutUint32(tiff[60:64], 72)

	copy(tiff[72:92], dateBytes)

	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 4+len(payload))
	seg[0] = 0xFF
	seg[1] = 0xE1
	binary.BigEndian.PutUint16(seg[2:4], uint16(len(payload)+2))
	copy(seg[4:], payload)
	return seg
}
