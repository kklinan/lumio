package metadata

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func buildMinimalTIFFExif(dateOrig, subSec string) []byte {
	// Little-endian TIFF:
	// [0..7]   "II" + 0x002A + offset(8)
	// [8..9]   IFD0 count = 1
	// [10..21] Tag 0x8769 (ExifIFDPointer), LONG(4), count=1, val=26
	// [22..25] Next IFD = 0
	// [26..27] ExifIFD count = 2
	// [28..39] Tag 0x9003 (DateTimeOriginal), ASCII(2), count=20, offset=56
	// [40..51] Tag 0x9291 (SubSecTimeOriginal), ASCII(2), inline <=4 bytes
	// [52..55] Next IFD = 0
	// [56..75] "2026:11:26 09:41:01\x00"
	buf := make([]byte, 76)
	copy(buf[0:2], "II")
	binary.LittleEndian.PutUint16(buf[2:4], 0x002A)
	binary.LittleEndian.PutUint32(buf[4:8], 8)

	// IFD0
	binary.LittleEndian.PutUint16(buf[8:10], 1)
	binary.LittleEndian.PutUint16(buf[10:12], 0x8769)
	binary.LittleEndian.PutUint16(buf[12:14], 4)
	binary.LittleEndian.PutUint32(buf[14:18], 1)
	binary.LittleEndian.PutUint32(buf[18:22], 26)

	// Exif SubIFD
	binary.LittleEndian.PutUint16(buf[26:28], 2)
	// Entry 1: DateTimeOriginal
	binary.LittleEndian.PutUint16(buf[28:30], 0x9003)
	binary.LittleEndian.PutUint16(buf[30:32], 2)
	binary.LittleEndian.PutUint32(buf[32:36], 20)
	binary.LittleEndian.PutUint32(buf[36:40], 56)
	// Entry 2: SubSecTimeOriginal (inline)
	binary.LittleEndian.PutUint16(buf[40:42], 0x9291)
	binary.LittleEndian.PutUint16(buf[42:44], 2)
	binary.LittleEndian.PutUint32(buf[44:48], uint32(len(subSec)+1))
	copy(buf[48:52], subSec+"\x00")

	copy(buf[56:76], dateOrig+"\x00")
	return buf
}

func TestExtractJPEGDate(t *testing.T) {
	tiff := buildMinimalTIFFExif("2026:11:26 09:41:01", "350")
	exifPayload := append([]byte("Exif\x00\x00"), tiff...)

	var jpg bytes.Buffer
	jpg.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(&jpg, binary.BigEndian, uint16(len(exifPayload)+2))
	jpg.Write(exifPayload)
	jpg.Write([]byte{0xFF, 0xD9})

	dir := t.TempDir()
	fp := filepath.Join(dir, "IMG_0001.JPG")
	if err := os.WriteFile(fp, jpg.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExtractFromFile(fp, "IMG_0001.JPG", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != MediaPhoto || res.Source != "EXIF" {
		t.Fatalf("unexpected kind/source: %+v", res)
	}
	want := time.Date(2026, 11, 26, 9, 41, 1, 350_000_000, time.Local)
	if !res.CaptureTime.Equal(want) {
		t.Fatalf("got %v, want %v", res.CaptureTime, want)
	}
}

func TestExtractHEIFDate(t *testing.T) {
	tiff := buildMinimalTIFFExif("2026:01:15 18:22:09", "12")
	// HEIF Exif item: 4-byte offset (0) + TIFF bytes
	exifItem := make([]byte, 4+len(tiff))
	binary.BigEndian.PutUint32(exifItem[0:4], 0)
	copy(exifItem[4:], tiff)

	makeBox := func(typ string, body []byte) []byte {
		b := make([]byte, 8+len(body))
		binary.BigEndian.PutUint32(b[0:4], uint32(len(b)))
		copy(b[4:8], typ)
		copy(b[8:], body)
		return b
	}

	// Build infe v2 for item_ID=1, item_type="Exif"
	infeBody := make([]byte, 13)
	infeBody[0] = 2 // version 2
	binary.BigEndian.PutUint16(infeBody[4:6], 1)
	copy(infeBody[8:12], "Exif")
	infeBox := makeBox("infe", infeBody)

	// Build iinf v0 (count = 1)
	iinfBody := make([]byte, 6+len(infeBox))
	iinfBody[0] = 0
	binary.BigEndian.PutUint16(iinfBody[4:6], 1)
	copy(iinfBody[6:], infeBox)
	iinfBox := makeBox("iinf", iinfBody)

	// Build idat holding exifItem, and iloc v1 pointing to idat offset 0
	idatBox := makeBox("idat", exifItem)

	ilocBody := new(bytes.Buffer)
	ilocBody.Write([]byte{1, 0, 0, 0}) // version 1, flags 0
	ilocBody.WriteByte(0x44)           // offset_size=4, length_size=4
	ilocBody.WriteByte(0x00)           // base_offset_size=0, index_size=0
	_ = binary.Write(ilocBody, binary.BigEndian, uint16(1)) // item_count=1
	_ = binary.Write(ilocBody, binary.BigEndian, uint16(1)) // item_ID=1
	_ = binary.Write(ilocBody, binary.BigEndian, uint16(1)) // construction_method=1 (idat)
	_ = binary.Write(ilocBody, binary.BigEndian, uint16(0)) // data_reference_index=0
	_ = binary.Write(ilocBody, binary.BigEndian, uint16(1)) // extent_count=1
	_ = binary.Write(ilocBody, binary.BigEndian, uint32(0)) // extent_offset=0
	_ = binary.Write(ilocBody, binary.BigEndian, uint32(len(exifItem)))
	ilocBox := makeBox("iloc", ilocBody.Bytes())

	metaBody := append([]byte{0, 0, 0, 0}, iinfBox...)
	metaBody = append(metaBody, ilocBox...)
	metaBody = append(metaBody, idatBox...)
	metaBox := makeBox("meta", metaBody)
	ftypBox := makeBox("ftyp", []byte("heic\x00\x00\x00\x00heicmif1"))

	heicData := append(ftypBox, metaBox...)
	dir := t.TempDir()
	fp := filepath.Join(dir, "IMG_9999.HEIC")
	if err := os.WriteFile(fp, heicData, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExtractFromFile(fp, "IMG_9999.HEIC", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "HEIC EXIF" {
		t.Fatalf("expected HEIC EXIF source, got %q", res.Source)
	}
	want := time.Date(2026, 1, 15, 18, 22, 9, 120_000_000, time.Local)
	if !res.CaptureTime.Equal(want) {
		t.Fatalf("got %v, want %v", res.CaptureTime, want)
	}
}

func TestExtractVideoDateMVHDAndFilename(t *testing.T) {
	makeBox := func(typ string, body []byte) []byte {
		b := make([]byte, 8+len(body))
		binary.BigEndian.PutUint32(b[0:4], uint32(len(b)))
		copy(b[4:8], typ)
		copy(b[8:], body)
		return b
	}

	targetUTC := time.Date(2026, 11, 26, 1, 41, 1, 0, time.UTC)
	epoch1904 := time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	secs := uint32(targetUTC.Sub(epoch1904).Seconds())

	mvhdBody := make([]byte, 24)
	mvhdBody[0] = 0 // version 0
	binary.BigEndian.PutUint32(mvhdBody[4:8], secs)
	moov := makeBox("moov", makeBox("mvhd", mvhdBody))
	ftyp := makeBox("ftyp", []byte("isom\x00\x00\x02\x00isommp42"))

	dir := t.TempDir()
	mp4Path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(mp4Path, append(ftyp, moov...), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExtractFromFile(mp4Path, "clip.mp4", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != MediaVideo || res.Source != "MP4/MOV MVHD" {
		t.Fatalf("unexpected video result: %+v", res)
	}
	if !res.CaptureTime.Equal(targetUTC.In(time.Local)) {
		t.Fatalf("got %v, want %v", res.CaptureTime, targetUTC.In(time.Local))
	}

	// Verify filename fallback
	fnTime, ok := ParseFilenameDate("VID_20261126_094101.mp4")
	if !ok || !fnTime.Equal(time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)) {
		t.Fatalf("ParseFilenameDate failed: %v, %v", fnTime, ok)
	}
}
