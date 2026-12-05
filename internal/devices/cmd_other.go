//go:build !windows

package devices

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
