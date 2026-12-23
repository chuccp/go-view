// Package device exposes native device status without cgo. Platform probes
// live under internal/device; this package owns the public device models,
// normalization and the Manager facade. Host and network information lives in
// the system package.
package device

import (
	"context"

	publicsystem "github.com/chuccp/go-view/system"
)

// Manager is the application-scoped device facade returned by
// Context.GetAdapter.
type Manager struct {
	source probeSource
}

// NewManager creates a device manager.
func NewManager() *Manager { return &Manager{} }

func (m *Manager) probes() probeSource {
	if m != nil && m.source != nil {
		return m.source
	}
	return defaultProbeSource{}
}

// Battery returns the current battery state.
func (m *Manager) Battery() (BatteryStatus, error) { return m.probes().Battery() }

// WiFi returns the current Wi-Fi state.
func (m *Manager) WiFi() (WiFiStatus, error) { return m.probes().WiFi() }

// Bluetooth returns the current Bluetooth controller state.
func (m *Manager) Bluetooth() (BluetoothStatus, error) { return m.probes().Bluetooth() }

// Cameras returns available cameras.
func (m *Manager) Cameras() ([]MediaDevice, error) { return m.probes().Cameras() }

// Microphones returns available microphones.
func (m *Manager) Microphones() ([]MediaDevice, error) { return m.probes().Microphones() }

// AudioOutputs returns available audio outputs.
func (m *Manager) AudioOutputs() ([]MediaDevice, error) { return m.probes().AudioOutputs() }

// CameraPermission returns camera permission.
func (m *Manager) CameraPermission() (PermissionState, error) {
	return m.probes().CameraPermission()
}

// MicrophonePermission returns microphone permission.
func (m *Manager) MicrophonePermission() (PermissionState, error) {
	return m.probes().MicrophonePermission()
}

// RequestCameraPermission requests camera access.
func (m *Manager) RequestCameraPermission(ctx context.Context) (PermissionState, error) {
	return m.probes().RequestCameraPermission(ctx)
}

// RequestMicrophonePermission requests microphone access.
func (m *Manager) RequestMicrophonePermission(ctx context.Context) (PermissionState, error) {
	return m.probes().RequestMicrophonePermission(ctx)
}

// System returns static system and process information.
func (m *Manager) System() publicsystem.SystemInfo { return m.probes().System() }

// Network returns current network interfaces.
func (m *Manager) Network() publicsystem.NetworkStatus { return m.probes().Network() }

// Snapshot reads the common system state and reports partial failures by key.
func (m *Manager) Snapshot() SystemSnapshot {
	snapshot := SystemSnapshot{
		System:  m.System(),
		Network: m.Network(),
		Errors:  make(map[string]string),
	}
	if battery, err := m.Battery(); err == nil {
		snapshot.Battery = &battery
	} else {
		snapshot.Errors["battery"] = err.Error()
	}
	if wifi, err := m.WiFi(); err == nil {
		snapshot.WiFi = wifi
	} else {
		snapshot.Errors["wifi"] = err.Error()
	}
	if bluetooth, err := m.Bluetooth(); err == nil {
		snapshot.Bluetooth = bluetooth
	} else {
		snapshot.Errors["bluetooth"] = err.Error()
	}
	return snapshot
}
