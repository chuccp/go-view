//go:build windows

package device

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

type windowsPnpDevice struct {
	FriendlyName string
	InstanceID   string `json:"InstanceId"`
}

func ProbeMediaDevices(kind MediaKind) ([]MediaReading, error) {
	switch kind {
	case MediaCamera:
		devices, err := probeWindowsPnpDevices("Camera")
		if err != nil {
			return nil, err
		}
		return windowsCameraReadings(devices), nil
	case MediaMicrophone, MediaAudioOutput:
		devices, err := probeWindowsPnpDevices("AudioEndpoint")
		if err != nil {
			return nil, err
		}
		return windowsAudioReadings(devices, kind), nil
	default:
		return nil, fmt.Errorf("device: unsupported media kind %q", kind)
	}
}

func ProbeMediaPermission(kind MediaKind) (PermissionReading, error) {
	subkey := "webcam"
	if kind == MediaMicrophone {
		subkey = "microphone"
	} else if kind != MediaCamera {
		return PermissionUnknown, fmt.Errorf("device: unsupported media kind %q", kind)
	}
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\`+subkey,
		registry.QUERY_VALUE,
	)
	if errors.Is(err, registry.ErrNotExist) {
		return PermissionUnknown, nil
	}
	if err != nil {
		return PermissionUnknown, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue("Value")
	if errors.Is(err, registry.ErrNotExist) {
		return PermissionUnknown, nil
	}
	if err != nil {
		return PermissionUnknown, err
	}
	return windowsConsentPermission(value), nil
}

func ProbeRequestMediaPermission(ctx context.Context, kind MediaKind) (PermissionReading, error) {
	if err := ctx.Err(); err != nil {
		return PermissionUnknown, err
	}
	return ProbeMediaPermission(kind)
}

func probeWindowsPnpDevices(class string) ([]windowsPnpDevice, error) {
	script := fmt.Sprintf(
		`[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; `+
			`$OutputEncoding=[System.Text.Encoding]::UTF8; `+
			`$devices = @(Get-PnpDevice -Class '%s' -ErrorAction SilentlyContinue | `+
			`Where-Object { $_.Status -eq 'OK' } | Select-Object FriendlyName,InstanceId); `+
			`ConvertTo-Json -InputObject $devices -Compress -Depth 3; exit 0`,
		class,
	)
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("device: enumerate %s devices: %w", class, err)
	}
	output = bytes.TrimSpace(output)
	if len(output) == 0 || bytes.Equal(output, []byte("null")) {
		return nil, nil
	}
	var devices []windowsPnpDevice
	if err := json.Unmarshal(output, &devices); err != nil {
		return nil, fmt.Errorf("device: decode %s devices: %w", class, err)
	}
	return devices, nil
}

func windowsCameraReadings(devices []windowsPnpDevice) []MediaReading {
	readings := make([]MediaReading, 0, len(devices))
	for _, device := range devices {
		if device.InstanceID == "" {
			continue
		}
		readings = append(readings, MediaReading{
			ID:   device.InstanceID,
			Name: device.FriendlyName,
			Kind: MediaCamera,
		})
	}
	return readings
}

func windowsAudioReadings(devices []windowsPnpDevice, kind MediaKind) []MediaReading {
	token := "{0.0.0.00000000}"
	if kind == MediaMicrophone {
		token = "{0.0.1.00000000}"
	}
	readings := make([]MediaReading, 0, len(devices))
	for _, device := range devices {
		id := strings.ToLower(device.InstanceID)
		if !strings.Contains(id, token) {
			continue
		}
		readings = append(readings, MediaReading{
			ID:   device.InstanceID,
			Name: device.FriendlyName,
			Kind: kind,
		})
	}
	return readings
}

func windowsConsentPermission(value string) PermissionReading {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "allow":
		return PermissionGranted
	case "deny":
		return PermissionDenied
	case "promptonaccess", "prompt":
		return PermissionNotDetermined
	default:
		return PermissionUnknown
	}
}
