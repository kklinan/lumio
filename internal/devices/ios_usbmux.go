package devices

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"runtime"
	"strings"
	"time"
)

type usbmuxDevice struct {
	DeviceID     string
	SerialNumber string
}

// listUSBMuxDevices queries Apple's local usbmuxd daemon (/var/run/usbmuxd on macOS,
// 127.0.0.1:27015 on Windows Apple Mobile Device Service) in pure Go.
func listUSBMuxDevices() []usbmuxDevice {
	var conn net.Conn
	var err error
	dialer := net.Dialer{Timeout: 600 * time.Millisecond}
	if runtime.GOOS == "windows" {
		conn, err = dialer.Dial("tcp", "127.0.0.1:27015")
	} else {
		conn, err = dialer.Dial("unix", "/var/run/usbmuxd")
	}
	if err != nil {
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))

	const plistBody = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>ClientVersionString</key>
	<string>lumio-1.0</string>
	<key>MessageType</key>
	<string>ListDevices</string>
	<key>ProgName</key>
	<string>Lumio</string>
</dict>
</plist>`

	totalLen := uint32(16 + len(plistBody))
	var hdr [16]byte
	binary.LittleEndian.PutUint32(hdr[0:4], totalLen)
	binary.LittleEndian.PutUint32(hdr[4:8], 1) // version 1 (plist)
	binary.LittleEndian.PutUint32(hdr[8:12], 8) // message type 8 = plist payload
	binary.LittleEndian.PutUint32(hdr[12:16], 1) // tag 1

	if _, err := conn.Write(hdr[:]); err != nil {
		return nil
	}
	if _, err := conn.Write([]byte(plistBody)); err != nil {
		return nil
	}

	var respHdr [16]byte
	if _, err := io.ReadFull(conn, respHdr[:]); err != nil {
		return nil
	}
	respLen := binary.LittleEndian.Uint32(respHdr[0:4])
	if respLen <= 16 || respLen > 2*1024*1024 {
		return nil
	}
	payload := make([]byte, respLen-16)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return nil
	}

	return parseUSBMuxDeviceListXML(string(payload))
}

func parseUSBMuxDeviceListXML(xmlStr string) []usbmuxDevice {
	var out []usbmuxDevice
	seen := map[string]bool{}

	// Split around <key>Properties</key> blocks in DeviceList.
	parts := strings.Split(xmlStr, "<key>Properties</key>")
	for i := 1; i < len(parts); i++ {
		block := parts[i]
		if endDict := strings.Index(block, "</dict>"); endDict > 0 {
			block = block[:endDict]
		}
		connType := extractPlistString(block, "ConnectionType")
		if connType != "" && !strings.EqualFold(connType, "USB") {
			continue
		}
		serial := extractPlistString(block, "SerialNumber")
		devID := extractPlistIntOrString(block, "DeviceID")
		if serial != "" && !seen[serial] {
			seen[serial] = true
			out = append(out, usbmuxDevice{
				DeviceID:     devID,
				SerialNumber: serial,
			})
		}
	}
	return out
}

func extractPlistString(xmlBlock, key string) string {
	tag, val := extractFirstPlistTagAfterKey(xmlBlock, key)
	if tag == "string" {
		return val
	}
	return ""
}

func extractPlistIntOrString(xmlBlock, key string) string {
	tag, val := extractFirstPlistTagAfterKey(xmlBlock, key)
	if tag == "string" || tag == "integer" {
		return val
	}
	return ""
}

func extractFirstPlistTagAfterKey(xmlBlock, key string) (string, string) {
	needle := "<key>" + key + "</key>"
	idx := strings.Index(xmlBlock, needle)
	if idx < 0 {
		return "", ""
	}
	rest := strings.TrimSpace(xmlBlock[idx+len(needle):])
	if !strings.HasPrefix(rest, "<") {
		return "", ""
	}
	gt := strings.IndexByte(rest, '>')
	if gt <= 1 {
		return "", ""
	}
	tagName := strings.TrimSpace(rest[1:gt])
	if strings.HasSuffix(tagName, "/") {
		return strings.TrimSuffix(tagName, "/"), ""
	}
	closeTag := "</" + tagName + ">"
	afterOpen := rest[gt+1:]
	endIdx := strings.Index(afterOpen, closeTag)
	if endIdx < 0 {
		return "", ""
	}
	return tagName, strings.TrimSpace(string(bytes.TrimSpace([]byte(afterOpen[:endIdx]))))
}
