package metadata

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"time"
)

type isoBox struct {
	typ         string
	offset      int64
	size        int64
	payloadOff  int64
	payloadSize int64
}

func readBoxes(r io.ReadSeeker, start, end int64) ([]isoBox, error) {
	if _, err := r.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	var boxes []isoBox
	pos := start
	var hdr [16]byte
	for pos+8 <= end && len(boxes) < 4096 {
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			break
		}
		if _, err := io.ReadFull(r, hdr[:8]); err != nil {
			break
		}
		sz32 := uint64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		headerLen := int64(8)
		var boxSize int64

		switch sz32 {
		case 0:
			boxSize = end - pos
		case 1:
			if pos+16 > end {
				return boxes, nil
			}
			if _, err := io.ReadFull(r, hdr[8:16]); err != nil {
				return boxes, nil
			}
			u64 := binary.BigEndian.Uint64(hdr[8:16])
			if u64 > uint64(end-pos) || u64 < 16 {
				return boxes, nil
			}
			boxSize = int64(u64)
			headerLen = 16
		default:
			if sz32 < 8 {
				return boxes, nil
			}
			boxSize = int64(sz32)
		}

		if typ == "uuid" {
			if headerLen+16 > boxSize {
				break
			}
			headerLen += 16
		}

		if pos+boxSize > end {
			boxSize = end - pos
		}
		if boxSize < headerLen {
			break
		}

		boxes = append(boxes, isoBox{
			typ:         typ,
			offset:      pos,
			size:        boxSize,
			payloadOff:  pos + headerLen,
			payloadSize: boxSize - headerLen,
		})
		pos += boxSize
	}
	return boxes, nil
}

// ExtractHEIFDate extracts the EXIF capture timestamp from HEIC/HEIF/AVIF containers.
func ExtractHEIFDate(r io.ReadSeeker, fileSize int64) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractHEIFInfo(r, fileSize)
	return t, src, ok
}

// ExtractHEIFInfo extracts EXIF capture timestamp and camera Make/Model from HEIC/HEIF/AVIF.
func ExtractHEIFInfo(r io.ReadSeeker, fileSize int64) (time.Time, string, string, string, bool) {
	if fileSize <= 16 {
		return time.Time{}, "", "", "", false
	}
	topBoxes, err := readBoxes(r, 0, fileSize)
	if err != nil {
		return time.Time{}, "", "", "", false
	}

	var camMake, camModel string
	for _, b := range topBoxes {
		if b.typ != "meta" || b.payloadSize < 4 {
			continue
		}
		// HEIF meta box is a FullBox (4-byte version+flags).
		childBoxes, err := readBoxes(r, b.payloadOff+4, b.payloadOff+b.payloadSize)
		if err != nil {
			continue
		}

		exifItemIDs := map[uint32]bool{}
		var ilocData []byte
		var idatData []byte

		for _, cb := range childBoxes {
			switch cb.typ {
			case "iinf":
				if cb.payloadSize <= 8*1024*1024 {
					if data, err := readBoxBytes(r, cb); err == nil {
						parseHEIFItemInfo(data, exifItemIDs)
					}
				}
			case "iloc":
				if cb.payloadSize <= 8*1024*1024 {
					ilocData, _ = readBoxBytes(r, cb)
				}
			case "idat":
				if cb.payloadSize <= 8*1024*1024 {
					idatData, _ = readBoxBytes(r, cb)
				}
			}
		}

		if len(exifItemIDs) == 0 || len(ilocData) == 0 {
			continue
		}

		items := parseHEIFItemLocations(ilocData)
		for _, loc := range items {
			if !exifItemIDs[loc.itemID] {
				continue
			}
			raw := assembleHEIFItem(r, fileSize, idatData, loc)
			if len(raw) < 10 {
				continue
			}
			// ISO/IEC 23008-12 Annex A.2.1: first 4 bytes are exif_tiff_header_offset.
			tiffShift := int(binary.BigEndian.Uint32(raw[0:4]))
			start := 4 + tiffShift
			if start >= 4 && start+8 <= len(raw) {
				candidate := raw[start:]
				if bytes.HasPrefix(candidate, []byte("Exif\x00\x00")) {
					candidate = candidate[6:]
				}
				t, mk, md, ok := ParseTIFFMeta(candidate)
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "HEIC EXIF", camMake, camModel, true
				}
			}
			// Fallback: search for "Exif\x00\x00" or TIFF magic near start of item.
			if idx := bytes.Index(raw[:min(len(raw), 64)], []byte("Exif\x00\x00")); idx >= 0 {
				t, mk, md, ok := ParseTIFFMeta(raw[idx+6:])
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "HEIC EXIF", camMake, camModel, true
				}
			}
		}
	}
	return time.Time{}, "", camMake, camModel, false
}

type heifExtent struct {
	offset uint64
	length uint64
}

type heifItemLoc struct {
	itemID             uint32
	constructionMethod uint8
	baseOffset         uint64
	extents            []heifExtent
}

func parseHEIFItemInfo(data []byte, exifIDs map[uint32]bool) {
	if len(data) < 6 {
		return
	}
	version := data[0]
	pos := 4
	var entryCount int
	if version == 0 {
		entryCount = int(binary.BigEndian.Uint16(data[pos : pos+2]))
		pos += 2
	} else {
		if pos+4 > len(data) {
			return
		}
		entryCount = int(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
	}
	for i := 0; i < entryCount && i < 4096 && pos+8 <= len(data); i++ {
		sz := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		if sz < 12 || pos+sz > len(data) {
			break
		}
		if typ == "infe" {
			infe := data[pos+8 : pos+sz]
			if len(infe) >= 8 {
				iv := infe[0]
				switch iv {
				case 2:
					if len(infe) >= 12 {
						id := uint32(binary.BigEndian.Uint16(infe[4:6]))
						itemType := string(infe[8:12])
						if itemType == "Exif" {
							exifIDs[id] = true
						}
					}
				case 3:
					if len(infe) >= 14 {
						id := binary.BigEndian.Uint32(infe[4:8])
						itemType := string(infe[10:14])
						if itemType == "Exif" {
							exifIDs[id] = true
						}
					}
				default:
					// v0/v1 null-terminated item_name, check if "Exif" appears
					if len(infe) >= 6 && bytes.Contains(infe[6:], []byte("Exif")) {
						id := uint32(binary.BigEndian.Uint16(infe[4:6]))
						exifIDs[id] = true
					}
				}
			}
		}
		pos += sz
	}
}

func parseHEIFItemLocations(data []byte) []heifItemLoc {
	if len(data) < 8 {
		return nil
	}
	version := data[0]
	offsetSize := int((data[4] >> 4) & 0x0F)
	lengthSize := int(data[4] & 0x0F)
	baseOffsetSize := int((data[5] >> 4) & 0x0F)
	indexSize := 0
	if version == 1 || version == 2 {
		indexSize = int(data[5] & 0x0F)
	}

	pos := 6
	var itemCount int
	if version < 2 {
		if pos+2 > len(data) {
			return nil
		}
		itemCount = int(binary.BigEndian.Uint16(data[pos : pos+2]))
		pos += 2
	} else if version == 2 {
		if pos+4 > len(data) {
			return nil
		}
		itemCount = int(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
	} else {
		return nil
	}

	var out []heifItemLoc
	for i := 0; i < itemCount && i < 4096; i++ {
		var loc heifItemLoc
		if version < 2 {
			if pos+2 > len(data) {
				return out
			}
			loc.itemID = uint32(binary.BigEndian.Uint16(data[pos : pos+2]))
			pos += 2
		} else {
			if pos+4 > len(data) {
				return out
			}
			loc.itemID = binary.BigEndian.Uint32(data[pos : pos+4])
			pos += 4
		}

		if version == 1 || version == 2 {
			if pos+2 > len(data) {
				return out
			}
			loc.constructionMethod = data[pos+1] & 0x0F
			pos += 2
		}

		// data_reference_index (2 bytes)
		if pos+2 > len(data) {
			return out
		}
		pos += 2

		var ok bool
		loc.baseOffset, pos, ok = readUintN(data, pos, baseOffsetSize)
		if !ok || pos+2 > len(data) {
			return out
		}

		extentCount := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		pos += 2
		for e := 0; e < extentCount && e < 256; e++ {
			if (version == 1 || version == 2) && indexSize > 0 {
				_, pos, ok = readUintN(data, pos, indexSize)
				if !ok {
					return out
				}
			}
			var extOff, extLen uint64
			extOff, pos, ok = readUintN(data, pos, offsetSize)
			if !ok {
				return out
			}
			extLen, pos, ok = readUintN(data, pos, lengthSize)
			if !ok {
				return out
			}
			loc.extents = append(loc.extents, heifExtent{offset: extOff, length: extLen})
		}
		out = append(out, loc)
	}
	return out
}

func assembleHEIFItem(r io.ReadSeeker, fileSize int64, idat []byte, loc heifItemLoc) []byte {
	var out []byte
	for _, ext := range loc.extents {
		if ext.length == 0 || ext.length > 8*1024*1024 || len(out)+int(ext.length) > 8*1024*1024 {
			break
		}
		start := loc.baseOffset + ext.offset
		switch loc.constructionMethod {
		case 0: // file_offset
			if start+ext.length > uint64(fileSize) {
				return nil
			}
			if _, err := r.Seek(int64(start), io.SeekStart); err != nil {
				return nil
			}
			chunk := make([]byte, ext.length)
			if _, err := io.ReadFull(r, chunk); err != nil {
				return nil
			}
			out = append(out, chunk...)
		case 1: // idat_offset
			if start+ext.length > uint64(len(idat)) {
				return nil
			}
			out = append(out, idat[start:start+ext.length]...)
		default:
			return nil
		}
	}
	return out
}

func readUintN(data []byte, pos, size int) (uint64, int, bool) {
	switch size {
	case 0:
		return 0, pos, true
	case 4:
		if pos+4 > len(data) {
			return 0, pos, false
		}
		return uint64(binary.BigEndian.Uint32(data[pos : pos+4])), pos + 4, true
	case 8:
		if pos+8 > len(data) {
			return 0, pos, false
		}
		return binary.BigEndian.Uint64(data[pos : pos+8]), pos + 8, true
	default:
		if size < 0 || size > 8 || pos+size > len(data) {
			return 0, pos, false
		}
		var v uint64
		for i := 0; i < size; i++ {
			v = (v << 8) | uint64(data[pos+i])
		}
		return v, pos + size, true
	}
}

func readBoxBytes(r io.ReadSeeker, b isoBox) ([]byte, error) {
	if _, err := r.Seek(b.payloadOff, io.SeekStart); err != nil {
		return nil, err
	}
	buf := make([]byte, b.payloadSize)
	_, err := io.ReadFull(r, buf)
	return buf, err
}

// ExtractVideoDate extracts capture timestamps from MP4/MOV/M4V/3GP containers.
func ExtractVideoDate(r io.ReadSeeker, fileSize int64) (time.Time, string, bool) {
	t, src, _, _, ok := ExtractVideoInfo(r, fileSize)
	return t, src, ok
}

// ExtractVideoInfo extracts capture timestamp and camera Make/Model from MP4/MOV/M4V/3GP.
func ExtractVideoInfo(r io.ReadSeeker, fileSize int64) (time.Time, string, string, string, bool) {
	if fileSize <= 16 {
		return time.Time{}, "", "", "", false
	}
	topBoxes, err := readBoxes(r, 0, fileSize)
	if err != nil {
		return time.Time{}, "", "", "", false
	}

	var mvhdFallback time.Time
	var camMake, camModel string
	for _, b := range topBoxes {
		if b.typ != "moov" {
			continue
		}
		moovChildren, err := readBoxes(r, b.payloadOff, b.payloadOff+b.payloadSize)
		if err != nil {
			continue
		}

		for _, mb := range moovChildren {
			switch mb.typ {
			case "meta":
				t, mk, md, ok := parseQuickTimeMetaInfo(r, mb)
				if mk != "" && camMake == "" {
					camMake = mk
				}
				if md != "" && camModel == "" {
					camModel = md
				}
				if ok {
					return t, "QuickTime Metadata", camMake, camModel, true
				}
			case "udta":
				if t, ok := parseQuickTimeUdtaDate(r, mb); ok {
					return t, "QuickTime UDTA", camMake, camModel, true
				}
			case "mvhd":
				if mvhdFallback.IsZero() {
					if t, ok := parseMVHDDate(r, mb); ok {
						mvhdFallback = t
					}
				}
			}
		}
	}

	if !mvhdFallback.IsZero() {
		return mvhdFallback, "MP4/MOV MVHD", camMake, camModel, true
	}
	return time.Time{}, "", camMake, camModel, false
}

func parseQuickTimeMetaDate(r io.ReadSeeker, metaBox isoBox) (time.Time, bool) {
	t, _, _, ok := parseQuickTimeMetaInfo(r, metaBox)
	return t, ok
}

func parseQuickTimeMetaInfo(r io.ReadSeeker, metaBox isoBox) (time.Time, string, string, bool) {
	if metaBox.payloadSize < 8 || metaBox.payloadSize > 8*1024*1024 {
		return time.Time{}, "", "", false
	}
	// QuickTime `meta` inside `moov` may start directly with child boxes (e.g. `hdlr`)
	// OR have a 4-byte FullBox version+flags header depending on muxer. Try both!
	for _, skip := range []int64{0, 4} {
		children, err := readBoxes(r, metaBox.payloadOff+skip, metaBox.payloadOff+metaBox.payloadSize)
		if err != nil || len(children) == 0 {
			continue
		}
		var keysData, ilstData []byte
		for _, cb := range children {
			if cb.typ == "keys" && cb.payloadSize <= 2*1024*1024 {
				keysData, _ = readBoxBytes(r, cb)
			} else if cb.typ == "ilst" && cb.payloadSize <= 4*1024*1024 {
				ilstData, _ = readBoxBytes(r, cb)
			}
		}
		if len(keysData) >= 8 && len(ilstData) >= 8 {
			t, mk, md, ok := matchQuickTimeKeysIlstInfo(keysData, ilstData)
			if ok || mk != "" || md != "" {
				return t, mk, md, ok
			}
		}
	}
	return time.Time{}, "", "", false
}

func matchQuickTimeKeysIlstInfo(keysData, ilstData []byte) (time.Time, string, string, bool) {
	if len(keysData) < 8 {
		return time.Time{}, "", "", false
	}
	count := int(binary.BigEndian.Uint32(keysData[4:8]))
	pos := 8
	dateIdx, makeIdx, modelIdx := -1, -1, -1
	for idx := 1; idx <= count && idx <= 2048 && pos+8 <= len(keysData); idx++ {
		ksz := int(binary.BigEndian.Uint32(keysData[pos : pos+4]))
		if ksz < 8 || pos+ksz > len(keysData) {
			break
		}
		keyName := strings.ToLower(string(keysData[pos+8 : pos+ksz]))
		switch {
		case dateIdx < 1 && (strings.Contains(keyName, "creationdate") || strings.Contains(keyName, "make.date")):
			dateIdx = idx
		case makeIdx < 1 && (keyName == "com.apple.quicktime.make" || strings.HasSuffix(keyName, ".make")):
			makeIdx = idx
		case modelIdx < 1 && (keyName == "com.apple.quicktime.model" || strings.HasSuffix(keyName, ".model")):
			modelIdx = idx
		}
		pos += ksz
	}
	if dateIdx < 1 && makeIdx < 1 && modelIdx < 1 {
		return time.Time{}, "", "", false
	}

	var gotTime time.Time
	var gotOK bool
	var camMake, camModel string
	ipos := 0
	for ipos+8 <= len(ilstData) {
		isz := int(binary.BigEndian.Uint32(ilstData[ipos : ipos+4]))
		itemIdx := int(binary.BigEndian.Uint32(ilstData[ipos+4 : ipos+8]))
		if isz < 8 || ipos+isz > len(ilstData) {
			break
		}
		valBox := ilstData[ipos+8 : ipos+isz]
		if len(valBox) >= 16 && string(valBox[4:8]) == "data" {
			dSz := int(binary.BigEndian.Uint32(valBox[0:4]))
			if dSz >= 16 && dSz <= len(valBox) {
				str := strings.TrimSpace(string(valBox[16:dSz]))
				switch itemIdx {
				case dateIdx:
					if !gotOK {
						if t, ok := parseFlexibleISODate(str); ok {
							gotTime, gotOK = t, true
						}
					}
				case makeIdx:
					if camMake == "" {
						camMake = str
					}
				case modelIdx:
					if camModel == "" {
						camModel = str
					}
				}
			}
		}
		ipos += isz
	}
	return gotTime, camMake, camModel, gotOK
}

func parseQuickTimeUdtaDate(r io.ReadSeeker, udtaBox isoBox) (time.Time, bool) {
	if udtaBox.payloadSize < 8 || udtaBox.payloadSize > 4*1024*1024 {
		return time.Time{}, false
	}
	data, err := readBoxBytes(r, udtaBox)
	if err != nil {
		return time.Time{}, false
	}
	pos := 0
	for pos+8 <= len(data) {
		sz := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		if sz < 8 || pos+sz > len(data) {
			break
		}
		typ := string(data[pos+4 : pos+8])
		if typ == "\xa9day" && sz > 12 {
			body := data[pos+8 : pos+sz]
			// QuickTime string atom starts with 2-byte strLen + 2-byte language code
			strLen := int(binary.BigEndian.Uint16(body[0:2]))
			var val string
			if 4+strLen <= len(body) && strLen > 0 {
				val = string(body[4 : 4+strLen])
			} else {
				val = string(bytes.Trim(body, "\x00 "))
			}
			if t, ok := parseFlexibleISODate(val); ok {
				return t, true
			}
		} else if typ == "meta" {
			sub := isoBox{
				typ:         "meta",
				offset:      udtaBox.payloadOff + int64(pos),
				size:        int64(sz),
				payloadOff:  udtaBox.payloadOff + int64(pos) + 8,
				payloadSize: int64(sz - 8),
			}
			if t, ok := parseQuickTimeMetaDate(r, sub); ok {
				return t, true
			}
		}
		pos += sz
	}
	return time.Time{}, false
}

func parseMVHDDate(r io.ReadSeeker, mvhd isoBox) (time.Time, bool) {
	if mvhd.payloadSize < 20 {
		return time.Time{}, false
	}
	var buf [20]byte
	if _, err := r.Seek(mvhd.payloadOff, io.SeekStart); err != nil {
		return time.Time{}, false
	}
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return time.Time{}, false
	}
	version := buf[0]
	var sec uint64
	if version == 0 {
		sec = uint64(binary.BigEndian.Uint32(buf[4:8]))
	} else if version == 1 {
		sec = binary.BigEndian.Uint64(buf[4:12])
	} else {
		return time.Time{}, false
	}
	if sec == 0 {
		return time.Time{}, false
	}
	// ISO/QuickTime epoch: 1904-01-01 00:00:00 UTC.
	epoch1904 := time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	if sec > 1<<50 {
		return time.Time{}, false
	}
	t := epoch1904.Add(time.Duration(sec) * time.Second).In(time.Local)
	// Ignore uninitialized camera clocks around 1904 or 1970.
	if t.Year() < 1980 || t.Year() > 2100 {
		return time.Time{}, false
	}
	return t, true
}
