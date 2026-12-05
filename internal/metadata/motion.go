package metadata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
)

var reMicroVideoOffset = regexp.MustCompile(`MicroVideoOffset=["'](\d+)["']`)

// DetectMotionPhoto checks whether jpegPath is an Android Motion Photo (Pixel / Samsung / Xiaomi)
// containing an embedded MP4 video trailer, returning the byte offset of the MP4 stream.
func DetectMotionPhoto(jpegPath string) (int64, bool) {
	f, err := os.Open(jpegPath)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, false
	}
	return detectMotionPhotoFromFile(f, info.Size())
}

func detectMotionPhotoFromFile(f *os.File, size int64) (int64, bool) {
	if size < 64 {
		return 0, false
	}
	// Read up to 128 KB from start to check JPEG SOI and XMP MotionPhoto / MicroVideo hints.
	headLen := min(size, int64(128*1024))
	head := make([]byte, headLen)
	n, err := f.ReadAt(head, 0)
	if err != nil && err != io.EOF {
		return 0, false
	}
	head = head[:n]
	if len(head) < 4 || head[0] != 0xFF || head[1] != 0xD8 {
		return 0, false
	}

	// 1. Check explicit Google MicroVideoOffset attribute in XMP.
	if m := reMicroVideoOffset.FindSubmatch(head); len(m) == 2 {
		if delta, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && delta > 32 && delta < size {
			candOff := size - delta
			if isMP4FtypAt(f, candOff, size) {
				return candOff, true
			}
		}
	}

	hasXMPHint := bytes.Contains(head, []byte("MotionPhoto")) ||
		bytes.Contains(head, []byte("MicroVideo")) ||
		bytes.Contains(head, []byte("MotionPhoto_Data")) ||
		bytes.Contains(head, []byte("video/mp4"))

	// 2. Scan file for embedded MP4 ftyp header (scan full file up to 32 MB if XMP hint present,
	//    or tail 8 MB for Samsung/Xiaomi MotionPhoto_Data trailers without XMP header).
	var scanStart int64
	if hasXMPHint {
		if size > 32*1024*1024 {
			scanStart = size - 32*1024*1024
		}
	} else {
		if size > 8*1024*1024 {
			scanStart = size - 8*1024*1024
		}
	}

	// Fast streaming scan for "ftyp" signature in chunks with 16-byte overlap.
	const chunkSize = 256 * 1024
	buf := make([]byte, chunkSize+16)
	pos := scanStart
	for pos < size {
		readN, rerr := f.ReadAt(buf, pos)
		if readN <= 8 {
			break
		}
		slice := buf[:readN]
		searchFrom := 0
		for {
			idx := bytes.Index(slice[searchFrom:], []byte("ftyp"))
			if idx < 0 {
				break
			}
			absFtyp := pos + int64(searchFrom+idx)
			boxStart := absFtyp - 4
			if boxStart >= 2 && boxStart+12 <= size && isMP4FtypAt(f, boxStart, size) {
				// Require either XMP hint or preceding JPEG EOI (0xFF 0xD9) / Samsung MotionPhoto_Data marker.
				if hasXMPHint || hasPrecedingEOIOrMarker(f, boxStart) {
					return boxStart, true
				}
			}
			searchFrom += idx + 4
			if searchFrom >= len(slice) {
				break
			}
		}
		if rerr == io.EOF {
			break
		}
		pos += chunkSize
	}
	return 0, false
}

func isMP4FtypAt(f *os.File, off, fileSize int64) bool {
	if off < 0 || off+12 > fileSize {
		return false
	}
	var hdr [12]byte
	if _, err := f.ReadAt(hdr[:], off); err != nil {
		return false
	}
	boxSize := binary.BigEndian.Uint32(hdr[0:4])
	if boxSize < 12 || boxSize > 128 || int64(boxSize) > fileSize-off {
		return false
	}
	if string(hdr[4:8]) != "ftyp" {
		return false
	}
	brand := string(hdr[8:12])
	switch brand {
	case "isom", "mp41", "mp42", "M4V ", "qt  ", "avc1", "3gp4", "3gp5", "3gp6", "iso2", "iso5", "iso6":
		return true
	}
	return false
}

func hasPrecedingEOIOrMarker(f *os.File, boxStart int64) bool {
	lookback := min(boxStart, int64(128))
	if lookback < 2 {
		return false
	}
	buf := make([]byte, lookback)
	n, err := f.ReadAt(buf, boxStart-lookback)
	if err != nil && err != io.EOF {
		return false
	}
	buf = buf[:n]
	return bytes.Contains(buf, []byte{0xFF, 0xD9}) || bytes.Contains(buf, []byte("MotionPhoto_Data"))
}

// ExtractMotionPhotoVideo extracts the embedded MP4 video stream from an Android Motion Photo JPEG into dstPath.
func ExtractMotionPhotoVideo(jpegPath, dstPath string) error {
	off, ok := DetectMotionPhoto(jpegPath)
	if !ok {
		return errors.New("not a motion photo")
	}
	in, err := os.Open(jpegPath)
	if err != nil {
		return err
	}
	defer in.Close()
	if _, err := in.Seek(off, io.SeekStart); err != nil {
		return err
	}
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return closeErr
	}
	return nil
}
