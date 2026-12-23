package device

import (
	"errors"
	"time"
)

var errNoBattery = errors.New("device: no battery found")

// BatteryReading is a raw platform battery snapshot. Normalization happens in
// the public device package.
type BatteryReading struct {
	Present       bool
	Percent       int
	Charging      bool
	Full          bool
	PowerSource   string
	TimeRemaining time.Duration
	TimeToFull    time.Duration
}

// WiFiReading is a raw platform Wi-Fi snapshot.
type WiFiReading struct {
	Supported      bool
	Enabled        bool
	Connected      bool
	SSID           string
	SignalStrength int
	InterfaceName  string
}

// BluetoothReading is a raw platform Bluetooth snapshot.
type BluetoothReading struct {
	Supported bool
	Enabled   bool
}

// MediaKind identifies a media device category at the platform boundary.
type MediaKind string

const (
	MediaCamera      MediaKind = "camera"
	MediaMicrophone  MediaKind = "microphone"
	MediaAudioOutput MediaKind = "audio_output"
)

// MediaReading is a raw platform media device.
type MediaReading struct {
	ID           string
	Name         string
	Manufacturer string
	Kind         MediaKind
	Default      bool
}

// PermissionReading is a raw privacy permission state.
type PermissionReading string

const (
	PermissionUnknown       PermissionReading = "unknown"
	PermissionNotDetermined PermissionReading = "not_determined"
	PermissionRestricted    PermissionReading = "restricted"
	PermissionDenied        PermissionReading = "denied"
	PermissionGranted       PermissionReading = "granted"
)
