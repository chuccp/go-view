package device

import (
	"reflect"
	"testing"
	"time"

	internaldevice "github.com/chuccp/go-view/internal/device"
)

func TestConvertBattery(t *testing.T) {
	reading := internaldevice.BatteryReading{
		Present:       true,
		Percent:       42,
		Charging:      true,
		PowerSource:   string(PowerSourceBattery),
		TimeRemaining: 3 * time.Minute,
		TimeToFull:    time.Hour,
	}
	want := BatteryStatus{
		Present:       true,
		Percent:       42,
		Charging:      true,
		PowerSource:   PowerSourceBattery,
		TimeRemaining: 3 * time.Minute,
		TimeToFull:    time.Hour,
	}
	if got := convertBattery(reading); !reflect.DeepEqual(got, want) {
		t.Fatalf("convertBattery = %+v, want %+v", got, want)
	}
	reading.Percent = 100
	reading.PowerSource = string(PowerSourceBattery)
	got := convertBattery(reading)
	if !got.Full || got.PowerSource != PowerSourceAC {
		t.Fatalf("full battery = %+v", got)
	}
}

func TestConvertWiFiAndBluetooth(t *testing.T) {
	wifi := internaldevice.WiFiReading{
		Supported:      true,
		Enabled:        true,
		Connected:      true,
		SSID:           "office",
		SignalStrength: 77,
		InterfaceName:  "wlan0",
	}
	wantWiFi := WiFiStatus{
		Supported:      true,
		Enabled:        true,
		Connected:      true,
		SSID:           "office",
		SignalStrength: 77,
		InterfaceName:  "wlan0",
	}
	if got := convertWiFi(wifi); got != wantWiFi {
		t.Fatalf("convertWiFi = %+v, want %+v", got, wantWiFi)
	}
	bluetooth := internaldevice.BluetoothReading{Supported: true, Enabled: false}
	if got := convertBluetooth(bluetooth); got != (BluetoothStatus{Supported: true}) {
		t.Fatalf("convertBluetooth = %+v", got)
	}
}

func TestConvertMediaDeviceKinds(t *testing.T) {
	for _, kind := range []internaldevice.MediaKind{
		internaldevice.MediaCamera,
		internaldevice.MediaMicrophone,
		internaldevice.MediaAudioOutput,
	} {
		reading := internaldevice.MediaReading{
			ID:           "id",
			Name:         "name",
			Manufacturer: "maker",
			Kind:         kind,
			Default:      true,
		}
		want := MediaDevice{
			ID:           "id",
			Name:         "name",
			Manufacturer: "maker",
			Kind:         MediaDeviceKind(kind),
			Default:      true,
		}
		if got := convertMediaDevice(reading); got != want {
			t.Fatalf("convertMediaDevice(%q) = %+v, want %+v", kind, got, want)
		}
	}
	if MediaDeviceCamera != "camera" || MediaDeviceMicrophone != "microphone" || MediaDeviceAudioOutput != "audio_output" {
		t.Fatal("media device kind strings changed")
	}
}

func TestConvertPermission(t *testing.T) {
	tests := []struct {
		reading internaldevice.PermissionReading
		want    PermissionState
	}{
		{internaldevice.PermissionUnknown, PermissionUnknown},
		{internaldevice.PermissionNotDetermined, PermissionNotDetermined},
		{internaldevice.PermissionRestricted, PermissionRestricted},
		{internaldevice.PermissionDenied, PermissionDenied},
		{internaldevice.PermissionGranted, PermissionGranted},
	}
	for _, tt := range tests {
		if got := convertPermission(tt.reading); got != tt.want || string(got) != string(tt.reading) {
			t.Fatalf("convertPermission(%q) = %q, want %q", tt.reading, got, tt.want)
		}
	}
}
