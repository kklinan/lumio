package devices

import "testing"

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
