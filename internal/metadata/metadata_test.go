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

func TestExtractJPEGCameraMakeModelAndFormat(t *testing.T) {
	// Little-endian TIFF with IFD0: Make (0x010F), Model (0x0110), ExifIFDPointer (0x8769)
	makeStr := "Apple\x00"
	modelStr := "iPhone 16 Pro\x00"
	dateStr := "2026:11:26 09:41:01\x00"

	buf := make([]byte, 160)
	copy(buf[0:2], "II")
	binary.LittleEndian.PutUint16(buf[2:4], 0x002A)
	binary.LittleEndian.PutUint32(buf[4:8], 8)

	// IFD0: 3 entries at offset 8 -> ends at 8 + 2 + 36 + 4 = 50
	binary.LittleEndian.PutUint16(buf[8:10], 3)
	// Entry 1: Make (0x010F) at offset 100
	binary.LittleEndian.PutUint16(buf[10:12], 0x010F)
	binary.LittleEndian.PutUint16(buf[12:14], 2)
	binary.LittleEndian.PutUint32(buf[14:18], uint32(len(makeStr)))
	binary.LittleEndian.PutUint32(buf[18:22], 100)
	// Entry 2: Model (0x0110) at offset 110
	binary.LittleEndian.PutUint16(buf[22:24], 0x0110)
	binary.LittleEndian.PutUint16(buf[24:26], 2)
	binary.LittleEndian.PutUint32(buf[26:30], uint32(len(modelStr)))
	binary.LittleEndian.PutUint32(buf[30:34], 110)
	// Entry 3: ExifIFDPointer at offset 56
	binary.LittleEndian.PutUint16(buf[34:36], 0x8769)
	binary.LittleEndian.PutUint16(buf[36:38], 4)
	binary.LittleEndian.PutUint32(buf[38:42], 1)
	binary.LittleEndian.PutUint32(buf[42:46], 56)

	// Exif SubIFD at 56: 1 entry DateTimeOriginal at offset 130
	binary.LittleEndian.PutUint16(buf[56:58], 1)
	binary.LittleEndian.PutUint16(buf[58:60], 0x9003)
	binary.LittleEndian.PutUint16(buf[60:62], 2)
	binary.LittleEndian.PutUint32(buf[62:66], uint32(len(dateStr)))
	binary.LittleEndian.PutUint32(buf[66:70], 130)

	copy(buf[100:], makeStr)
	copy(buf[110:], modelStr)
	copy(buf[130:], dateStr)

	exifPayload := append([]byte("Exif\x00\x00"), buf...)
	var jpg bytes.Buffer
	jpg.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(&jpg, binary.BigEndian, uint16(len(exifPayload)+2))
	jpg.Write(exifPayload)
	jpg.Write([]byte{0xFF, 0xD9})

	fp := filepath.Join(t.TempDir(), "IMG_CAM.JPG")
	if err := os.WriteFile(fp, jpg.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ExtractFromFile(fp, "IMG_CAM.JPG", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res.CameraMake != "Apple" || res.CameraModel != "iPhone 16 Pro" {
		t.Fatalf("unexpected camera info: make=%q model=%q", res.CameraMake, res.CameraModel)
	}
	if got := FormatCameraName(res.CameraMake, res.CameraModel); got != "iPhone_16_Pro" {
		t.Fatalf("FormatCameraName got %q, want iPhone_16_Pro", got)
	}
	if got := FormatCameraName("Sony", "ILCE-7M4"); got != "Sony_ILCE-7M4" {
		t.Fatalf("FormatCameraName(Sony, ILCE-7M4) got %q, want Sony_ILCE-7M4", got)
	}
	if got := FormatCameraName("Canon", "Canon EOS R5"); got != "Canon_EOS_R5" {
		t.Fatalf("FormatCameraName(Canon, Canon EOS R5) got %q, want Canon_EOS_R5", got)
	}
}

func TestDetectAndExtractAndroidMotionPhoto(t *testing.T) {
	// Build synthetic JPEG with XMP MotionPhoto header + EOI + embedded MP4 ftyp box.
	xmp := []byte("http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta GCamera:MotionPhoto=\"1\"></x:xmpmeta>")
	mp4Payload := []byte{
		0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm',
		0x00, 0x00, 0x02, 0x00, 'i', 's', 'o', 'm', 'm', 'p', '4', '2',
		0x00, 0x00, 0x00, 0x08, 'f', 'r', 'e', 'e',
	}
	var jpg bytes.Buffer
	jpg.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(&jpg, binary.BigEndian, uint16(len(xmp)+2))
	jpg.Write(xmp)
	jpg.Write([]byte{0xFF, 0xD9})
	wantOffset := int64(jpg.Len())
	jpg.Write(mp4Payload)

	dir := t.TempDir()
	fp := filepath.Join(dir, "PXL_20261126_094101.MP.jpg")
	if err := os.WriteFile(fp, jpg.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExtractFromFile(fp, filepath.Base(fp), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.MotionPhoto || res.MotionVideoOffset != wantOffset {
		t.Fatalf("expected MotionPhoto=true offset=%d, got %+v", wantOffset, res)
	}

	outMP4 := filepath.Join(dir, "extracted.mp4")
	if err := ExtractMotionPhotoVideo(fp, outMP4); err != nil {
		t.Fatalf("ExtractMotionPhotoVideo failed: %v", err)
	}
	gotMP4, err := os.ReadFile(outMP4)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotMP4, mp4Payload) {
		t.Fatalf("extracted MP4 bytes mismatch: got %d bytes, want %d bytes", len(gotMP4), len(mp4Payload))
	}
}

func TestWriteJPEGExifDateTime(t *testing.T) {
	dir := t.TempDir()

	// 1. Existing EXIF JPEG: patch in-place without re-encoding pixels.
	tiff := buildMinimalTIFFExif("2026:11:26 09:41:01", "000")
	exifPayload := append([]byte("Exif\x00\x00"), tiff...)
	var jpgWithExif bytes.Buffer
	jpgWithExif.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(&jpgWithExif, binary.BigEndian, uint16(len(exifPayload)+2))
	jpgWithExif.Write(exifPayload)
	jpgWithExif.Write([]byte{0xFF, 0xD9})

	p1 := filepath.Join(dir, "with_exif.jpg")
	if err := os.WriteFile(p1, jpgWithExif.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	newTime := time.Date(2026, 12, 1, 17, 41, 1, 0, time.Local)
	if err := WriteJPEGExifDateTime(p1, newTime); err != nil {
		t.Fatalf("WriteJPEGExifDateTime (existing) failed: %v", err)
	}
	res1, err := ExtractFromFile(p1, "with_exif.jpg", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res1.Source != "EXIF" || !res1.CaptureTime.Equal(newTime) {
		t.Fatalf("expected patched EXIF time %v, got %+v", newTime, res1)
	}

	// 2. Stripped JPEG (no EXIF APP1): inserts valid minimal EXIF segment cleanly.
	p2 := filepath.Join(dir, "stripped.jpg")
	if err := os.WriteFile(p2, []byte{0xFF, 0xD8, 0xFF, 0xD9}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteJPEGExifDateTime(p2, newTime); err != nil {
		t.Fatalf("WriteJPEGExifDateTime (stripped) failed: %v", err)
	}
	res2, err := ExtractFromFile(p2, "stripped.jpg", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Source != "EXIF" || !res2.CaptureTime.Equal(newTime) {
		t.Fatalf("expected inserted EXIF time %v, got %+v", newTime, res2)
	}
}

func TestScreenshotDetection(t *testing.T) {
	dir := t.TempDir()

	// 1. iOS PNG screenshot (IMG_4821.PNG) -> detected even without "screenshot" in filename
	iosPNG := filepath.Join(dir, "IMG_4821.PNG")
	_ = os.WriteFile(iosPNG, []byte("\x89PNG\r\n\x1a\n"), 0o644)
	r1, err := ExtractFromFile(iosPNG, "IMG_4821.PNG", time.Time{})
	if err != nil || !r1.IsScreenshot {
		t.Fatalf("expected iOS IMG_4821.PNG to be detected as screenshot, got %+v err=%v", r1, err)
	}

	// 2. Android/Windows file inside Screenshots/ directory with opaque numeric name -> detected
	scDir := filepath.Join(dir, "Screenshots")
	_ = os.MkdirAll(scDir, 0o755)
	androidSc := filepath.Join(scDir, "1000051210.jpg")
	_ = os.WriteFile(androidSc, []byte{0xFF, 0xD8, 0xFF, 0xD9}, 0o644)
	r2, err := ExtractFromFile(androidSc, "1000051210.jpg", time.Time{})
	if err != nil || !r2.IsScreenshot {
		t.Fatalf("expected file inside Screenshots/ dir to be detected as screenshot, got %+v err=%v", r2, err)
	}

	// 3. Embedded EXIF/XMP "Screenshot" marker inside renamed JPEG -> detected
	markerJPG := filepath.Join(dir, "renamed.jpg")
	_ = os.WriteFile(markerJPG, append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10}, []byte("UserComment:Screenshot\xFF\xD9")...), 0o644)
	r3, err := ExtractFromFile(markerJPG, "renamed.jpg", time.Time{})
	if err != nil || !r3.IsScreenshot {
		t.Fatalf("expected embedded Screenshot marker to be detected, got %+v err=%v", r3, err)
	}

	// 4. Normal camera photo IMG_4821.JPG -> NOT falsely flagged
	normalJPG := filepath.Join(dir, "IMG_4821.JPG")
	_ = os.WriteFile(normalJPG, []byte{0xFF, 0xD8, 0xFF, 0xD9}, 0o644)
	r4, err := ExtractFromFile(normalJPG, "IMG_4821.JPG", time.Time{})
	if err != nil || r4.IsScreenshot {
		t.Fatalf("normal camera photo IMG_4821.JPG must NOT be flagged as screenshot, got %+v err=%v", r4, err)
	}
}
