package provision

import "strings"

func IsRouterOSImage(osType, imageID string) bool {
	hay := strings.ToLower(strings.TrimSpace(osType) + " " + strings.TrimSpace(imageID))
	return strings.Contains(hay, "routeros") || strings.Contains(hay, XEC2ImageRouterOS)
}

func SupportsSSHKeyInject(osType, imageID string) bool {
	if strings.EqualFold(strings.TrimSpace(osType), XEC2OSWindows) {
		return false
	}
	return !IsRouterOSImage(osType, imageID)
}

// IsXVDIImage reports whether the image is an XVDI golden workstation
// (Ubuntu desktop + xvpn-client + VSCode/Cursor pré-instalados, issue #174).
// XVDI guests bootstrap the VPN via a NoCloud cloud-init seed at first boot.
func IsXVDIImage(osType, imageID string) bool {
	hay := strings.ToLower(strings.TrimSpace(osType) + " " + strings.TrimSpace(imageID))
	return strings.Contains(hay, "xvdi")
}
