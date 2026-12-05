//go:build !darwin

package metadata

func hasOSScreenshotAttr(_ string) bool {
	return false
}
