//go:build !darwin && !windows && !linux

package device

import "context"

var errMediaUnsupported = unsupportedError("device: media device enumeration is not implemented on this platform")

func ProbeMediaDevices(MediaKind) ([]MediaReading, error) {
	return nil, errMediaUnsupported
}

func ProbeMediaPermission(MediaKind) (PermissionReading, error) {
	return PermissionUnknown, errMediaUnsupported
}

func ProbeRequestMediaPermission(context.Context, MediaKind) (PermissionReading, error) {
	return PermissionUnknown, errMediaUnsupported
}
