package device

import (
	"time"

	publicsystem "github.com/chuccp/go-view/system"
)

// PowerSource identifies the current external power state.
type PowerSource string

const (
	PowerSourceUnknown PowerSource = "unknown"
	PowerSourceBattery PowerSource = "battery"
	PowerSourceAC      PowerSource = "ac"
)

// BatteryStatus is a snapshot of the system battery.
type BatteryStatus struct {
	Present       bool
	Percent       int
	Charging      bool
	Full          bool
	PowerSource   PowerSource
	TimeRemaining time.Duration
	TimeToFull    time.Duration
}

// WiFiStatus describes the system Wi-Fi interface.
type WiFiStatus struct {
	Supported      bool
	Enabled        bool
	Connected      bool
	SSID           string
	SignalStrength int
	InterfaceName  string
}

// BluetoothStatus describes the Bluetooth controller.
type BluetoothStatus struct {
	Supported bool
	Enabled   bool
}

// MediaDeviceKind identifies a capture or playback device.
type MediaDeviceKind string

const (
	MediaDeviceCamera      MediaDeviceKind = "camera"
	MediaDeviceMicrophone  MediaDeviceKind = "microphone"
	MediaDeviceAudioOutput MediaDeviceKind = "audio_output"
)

// MediaDevice describes a camera, microphone or audio output.
type MediaDevice struct {
	ID           string
	Name         string
	Manufacturer string
	Kind         MediaDeviceKind
	Default      bool
}

// PermissionState is a privacy permission state.
type PermissionState string

const (
	PermissionUnknown       PermissionState = "unknown"
	PermissionNotDetermined PermissionState = "not_determined"
	PermissionRestricted    PermissionState = "restricted"
	PermissionDenied        PermissionState = "denied"
	PermissionGranted       PermissionState = "granted"
)

// SystemSnapshot combines low-cost system and device status.
type SystemSnapshot struct {
	System    publicsystem.SystemInfo
	Network   publicsystem.NetworkStatus
	Battery   *BatteryStatus
	WiFi      WiFiStatus
	Bluetooth BluetoothStatus
	Errors    map[string]string
}
