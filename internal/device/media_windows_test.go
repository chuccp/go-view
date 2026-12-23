//go:build windows

package device

import (
	"os"
	"testing"
)

func TestWindowsAudioReadings(t *testing.T) {
	devices := []windowsPnpDevice{
		{FriendlyName: "Speakers", InstanceID: `SWD\MMDEVAPI\{0.0.0.00000000}.{A}`},
		{FriendlyName: "Microphone", InstanceID: `SWD\MMDEVAPI\{0.0.1.00000000}.{B}`},
		{FriendlyName: "Unknown", InstanceID: `SWD\MMDEVAPI\other`},
		{FriendlyName: "No ID"},
	}
	outputs := windowsAudioReadings(devices, MediaAudioOutput)
	if len(outputs) != 1 || outputs[0].ID != devices[0].InstanceID ||
		outputs[0].Name != "Speakers" || outputs[0].Kind != MediaAudioOutput {
		t.Fatalf("outputs = %+v", outputs)
	}
	microphones := windowsAudioReadings(devices, MediaMicrophone)
	if len(microphones) != 1 || microphones[0].ID != devices[1].InstanceID ||
		microphones[0].Name != "Microphone" || microphones[0].Kind != MediaMicrophone {
		t.Fatalf("microphones = %+v", microphones)
	}
}

func TestWindowsCameraReadings(t *testing.T) {
	devices := []windowsPnpDevice{
		{FriendlyName: "Webcam", InstanceID: `USB\VID_1234&PID_5678\1`},
		{FriendlyName: "No ID"},
	}
	readings := windowsCameraReadings(devices)
	if len(readings) != 1 || readings[0].ID != devices[0].InstanceID ||
		readings[0].Name != "Webcam" || readings[0].Kind != MediaCamera {
		t.Fatalf("cameras = %+v", readings)
	}
}

func TestWindowsConsentPermission(t *testing.T) {
	tests := []struct {
		value string
		want  PermissionReading
	}{
		{"Allow", PermissionGranted},
		{" Deny ", PermissionDenied},
		{"PromptOnAccess", PermissionNotDetermined},
		{"prompt", PermissionNotDetermined},
		{"", PermissionUnknown},
		{"unexpected", PermissionUnknown},
	}
	for _, tt := range tests {
		if got := windowsConsentPermission(tt.value); got != tt.want {
			t.Fatalf("windowsConsentPermission(%q) = %q, want %q", tt.value, got, tt.want)
		}
	}
}

func TestProbeMediaWindowsSmoke(t *testing.T) {
	if os.Getenv("GOUI_DEVICE_SMOKE") == "" {
		t.Skip("set GOUI_DEVICE_SMOKE=1 to query native media devices")
	}
	for _, kind := range []MediaKind{MediaCamera, MediaMicrophone, MediaAudioOutput} {
		devices, err := ProbeMediaDevices(kind)
		if err != nil {
			t.Fatalf("ProbeMediaDevices(%q): %v", kind, err)
		}
		for _, device := range devices {
			if device.Kind != kind || device.ID == "" {
				t.Fatalf("ProbeMediaDevices(%q) = %+v", kind, devices)
			}
		}
		t.Logf("%s = %+v", kind, devices)
	}
	for _, kind := range []MediaKind{MediaCamera, MediaMicrophone} {
		state, err := ProbeMediaPermission(kind)
		if err != nil {
			t.Fatalf("ProbeMediaPermission(%q): %v", kind, err)
		}
		t.Logf("%s permission = %s", kind, state)
	}
}
