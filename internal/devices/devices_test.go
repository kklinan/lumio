package devices

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"lumio/internal/organizer"
)

func TestParseUSBMuxDeviceListXML(t *testing.T) {
	sample := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>DeviceList</key>
	<array>
		<dict>
			<key>DeviceID</key>
			<integer>4</integer>
			<key>MessageType</key>
			<string>Attached</string>
			<key>Properties</key>
			<dict>
				<key>ConnectionType</key>
				<string>USB</string>
				<key>DeviceID</key>
				<integer>4</integer>
				<key>SerialNumber</key>
				<string>00008130-001A2B3C4D5E6F70</string>
			</dict>
		</dict>
	</array>
</dict>
</plist>`

	devs := parseUSBMuxDeviceListXML(sample)
	if len(devs) != 1 {
		t.Fatalf("expected 1 USB iOS device, got %d", len(devs))
	}
	if devs[0].SerialNumber != "00008130-001A2B3C4D5E6F70" || devs[0].DeviceID != "4" {
		t.Fatalf("unexpected parsed usbmux device: %+v", devs[0])
	}
}

func TestDeleteDeviceOriginalsGuard(t *testing.T) {
	tmp := t.TempDir()
	sdFile := filepath.Join(tmp, "IMG_SD.JPG")
	iosFile := filepath.Join(tmp, "IMG_IOS.HEIC")
	if err := os.WriteFile(sdFile, []byte("sd-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iosFile, []byte("ios-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	sdItem := organizer.SourceItem{
		ID:              sdFile,
		LocalPath:       sdFile,
		DevicePlatform:  string(PlatformMounted),
		DeviceTransport: string(TransportMounted),
	}
	iosItem := organizer.SourceItem{
		ID:               "afc:123:/DCIM/100APPLE/IMG_0001.HEIC",
		LocalPath:        iosFile,
		DevicePlatform:   string(PlatformIOS),
		DeviceTransport:  string(TransportAFC),
		DeviceSerial:     "123",
		DeviceRemotePath: "/DCIM/100APPLE/IMG_0001.HEIC",
	}
	iosMountedLike := organizer.SourceItem{
		ID:              "ios-mounted",
		LocalPath:       iosFile,
		DevicePlatform:  string(PlatformIOS),
		DeviceTransport: string(TransportMounted),
	}
	adbItem := organizer.SourceItem{
		ID:               "adb:dev1:/sdcard/DCIM/Camera/IMG_1.jpg",
		DevicePlatform:   string(PlatformAndroid),
		DeviceTransport:  string(TransportADB),
		DeviceSerial:     "dev1",
		DeviceRemotePath: "/sdcard/DCIM/Camera/IMG_1.jpg",
	}

	if !sdItem.CanDeleteDeviceOriginal() {
		t.Fatal("mounted storage item should be deletable")
	}
	if !adbItem.CanDeleteDeviceOriginal() {
		t.Fatal("Android ADB item should be deletable")
	}
	if iosItem.CanDeleteDeviceOriginal() || iosMountedLike.CanDeleteDeviceOriginal() {
		t.Fatal("iPhone/iOS item must NEVER be deletable")
	}

	deleted, failed := DeleteDeviceOriginals(context.Background(), []organizer.SourceItem{sdItem, iosItem, iosMountedLike}, nil)
	if deleted != 1 || failed != 0 {
		t.Fatalf("expected deleted=1 failed=0, got deleted=%d failed=%d", deleted, failed)
	}
	if _, err := os.Stat(sdFile); !os.IsNotExist(err) {
		t.Fatalf("expected SD file to be deleted, stat err=%v", err)
	}
	if _, err := os.Stat(iosFile); err != nil {
		t.Fatalf("iOS file must remain intact, stat err=%v", err)
	}
}

func TestScanLinuxMountRoots(t *testing.T) {
	tmp := t.TempDir()
	mediaRoot := filepath.Join(tmp, "media")
	gvfsRoot := filepath.Join(tmp, "gvfs")

	sdDCIM := filepath.Join(mediaRoot, "CAMERA_SD", "DCIM")
	mtpDCIM := filepath.Join(gvfsRoot, "mtp:host=Google_Pixel_9", "Internal shared storage", "DCIM")
	afcDCIM := filepath.Join(gvfsRoot, "afc:host=00008130", "DCIM")
	for _, d := range []string{sdDCIM, mtpDCIM, afcDCIM} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	devs := scanLinuxMountRoots([]string{mediaRoot, gvfsRoot})
	if len(devs) != 3 {
		t.Fatalf("expected 3 Linux mounted DCIM devices, got %d: %+v", len(devs), devs)
	}

	byMount := map[string]Device{}
	for _, d := range devs {
		byMount[d.MountRoot] = d
	}
	if byMount[sdDCIM].Platform != PlatformMounted {
		t.Errorf("expected SD card PlatformMounted, got %+v", byMount[sdDCIM])
	}
	if byMount[mtpDCIM].Platform != PlatformAndroid {
		t.Errorf("expected GVFS MTP PlatformAndroid, got %+v", byMount[mtpDCIM])
	}
	if byMount[afcDCIM].Platform != PlatformIOS {
		t.Errorf("expected GVFS AFC PlatformIOS (read-only guard), got %+v", byMount[afcDCIM])
	}
}
