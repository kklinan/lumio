//go:build !windows

package devices

import (
	"context"
	"errors"
)

func detectWPDDevices(_ context.Context) []Device {
	return nil
}

func listWPDMedia(_ context.Context, _ Device) ([]RemoteFile, error) {
	return nil, errors.New("Windows WPD 仅在 Windows 平台可用")
}

func pullWPDFile(_ context.Context, _ Device, _, _ string) error {
	return errors.New("Windows WPD 仅在 Windows 平台可用")
}
