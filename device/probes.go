package device

import (
	"context"

	publicsystem "github.com/chuccp/go-view/system"
)

// probeSource is the Manager's internal seam over platform probes. It keeps
// Manager testable without changing the public API.
type probeSource interface {
	Battery() (BatteryStatus, error)
	WiFi() (WiFiStatus, error)
	Bluetooth() (BluetoothStatus, error)
	Cameras() ([]MediaDevice, error)
	Microphones() ([]MediaDevice, error)
	AudioOutputs() ([]MediaDevice, error)
	CameraPermission() (PermissionState, error)
	MicrophonePermission() (PermissionState, error)
	RequestCameraPermission(context.Context) (PermissionState, error)
	RequestMicrophonePermission(context.Context) (PermissionState, error)
	System() publicsystem.SystemInfo
	Network() publicsystem.NetworkStatus
}

type defaultProbeSource struct{}

func (defaultProbeSource) Battery() (BatteryStatus, error) { return Battery() }

func (defaultProbeSource) WiFi() (WiFiStatus, error) { return WiFi() }

func (defaultProbeSource) Bluetooth() (BluetoothStatus, error) { return Bluetooth() }

func (defaultProbeSource) Cameras() ([]MediaDevice, error) { return Cameras() }

func (defaultProbeSource) Microphones() ([]MediaDevice, error) { return Microphones() }

func (defaultProbeSource) AudioOutputs() ([]MediaDevice, error) { return AudioOutputs() }

func (defaultProbeSource) CameraPermission() (PermissionState, error) {
	return CameraPermission()
}

func (defaultProbeSource) MicrophonePermission() (PermissionState, error) {
	return MicrophonePermission()
}

func (defaultProbeSource) RequestCameraPermission(ctx context.Context) (PermissionState, error) {
	return RequestCameraPermission(ctx)
}

func (defaultProbeSource) RequestMicrophonePermission(ctx context.Context) (PermissionState, error) {
	return RequestMicrophonePermission(ctx)
}

func (defaultProbeSource) System() publicsystem.SystemInfo { return publicsystem.Info() }

func (defaultProbeSource) Network() publicsystem.NetworkStatus { return publicsystem.Network() }

var _ probeSource = defaultProbeSource{}
