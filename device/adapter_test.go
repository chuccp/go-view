package device

import (
	"context"
	"errors"
	"testing"
)

func TestWiFiAndBluetoothAdapters(t *testing.T) {
	source := &fakeProbeSource{
		wifiFn: func() (WiFiStatus, error) {
			return WiFiStatus{Supported: true, SSID: "office"}, nil
		},
		bluetoothFn: func() (BluetoothStatus, error) {
			return BluetoothStatus{Supported: false}, nil
		},
	}
	manager := &Manager{source: source}
	wifi := NewWiFiAdapter(manager)
	if !wifi.Supported() {
		t.Fatal("WiFi adapter reported unsupported")
	}
	if status, err := wifi.Status(); err != nil || status.SSID != "office" {
		t.Fatalf("WiFi status = %+v, %v", status, err)
	}
	bluetooth := NewBluetoothAdapter(manager)
	if bluetooth.Supported() {
		t.Fatal("Bluetooth adapter reported support")
	}
	boom := errors.New("boom")
	source.wifiFn = func() (WiFiStatus, error) { return WiFiStatus{}, boom }
	if wifi.Supported() {
		t.Fatal("failed WiFi probe reported support")
	}
	if _, err := wifi.Status(); !errors.Is(err, boom) {
		t.Fatalf("WiFi error = %v", err)
	}
}

func TestMediaAdapters(t *testing.T) {
	ctx := context.Background()
	source := &fakeProbeSource{
		camerasFn: func() ([]MediaDevice, error) {
			return []MediaDevice{{ID: "camera"}}, nil
		},
		microphonesFn: func() ([]MediaDevice, error) {
			return []MediaDevice{{ID: "microphone"}}, nil
		},
		audioOutputsFn: func() ([]MediaDevice, error) {
			return []MediaDevice{{ID: "output"}}, nil
		},
		cameraPermissionFn: func() (PermissionState, error) {
			return PermissionGranted, nil
		},
		microphonePermissionFn: func() (PermissionState, error) {
			return PermissionNotDetermined, nil
		},
		requestCameraPermissionFn: func(context.Context) (PermissionState, error) {
			return PermissionGranted, nil
		},
		requestMicrophonePermissionFn: func(context.Context) (PermissionState, error) {
			return PermissionGranted, nil
		},
	}
	manager := &Manager{source: source}
	camera := NewCameraAdapter(manager)
	if !camera.Supported() {
		t.Fatal("camera adapter reported unsupported")
	}
	if devices, err := camera.List(); err != nil || len(devices) != 1 || devices[0].ID != "camera" {
		t.Fatalf("cameras = %+v, %v", devices, err)
	}
	if state, err := camera.Permission(); err != nil || state != PermissionGranted {
		t.Fatalf("camera permission = %v, %v", state, err)
	}
	if state, err := camera.RequestPermission(ctx); err != nil || state != PermissionGranted {
		t.Fatalf("camera request = %v, %v", state, err)
	}

	microphone := NewMicrophoneAdapter(manager)
	if !microphone.Supported() {
		t.Fatal("microphone adapter reported unsupported")
	}
	if devices, err := microphone.List(); err != nil || len(devices) != 1 || devices[0].ID != "microphone" {
		t.Fatalf("microphones = %+v, %v", devices, err)
	}
	if state, err := microphone.Permission(); err != nil || state != PermissionNotDetermined {
		t.Fatalf("microphone permission = %v, %v", state, err)
	}
	if state, err := microphone.RequestPermission(ctx); err != nil || state != PermissionGranted {
		t.Fatalf("microphone request = %v, %v", state, err)
	}

	audioOutput := NewAudioOutputAdapter(manager)
	if !audioOutput.Supported() {
		t.Fatal("audio output adapter reported unsupported")
	}
	if devices, err := audioOutput.List(); err != nil || len(devices) != 1 || devices[0].ID != "output" {
		t.Fatalf("audio outputs = %+v, %v", devices, err)
	}

	boom := errors.New("boom")
	source.camerasFn = func() ([]MediaDevice, error) { return nil, boom }
	source.microphonesFn = func() ([]MediaDevice, error) { return nil, boom }
	source.audioOutputsFn = func() ([]MediaDevice, error) { return nil, boom }
	if camera.Supported() || microphone.Supported() || audioOutput.Supported() {
		t.Fatal("failed media probe reported support")
	}
}

func TestAdapterConstructorsAcceptNilManager(t *testing.T) {
	adapters := []any{
		NewWiFiAdapter(nil),
		NewBluetoothAdapter(nil),
		NewCameraAdapter(nil),
		NewMicrophoneAdapter(nil),
		NewAudioOutputAdapter(nil),
	}
	for i, adapter := range adapters {
		if adapter == nil {
			t.Fatalf("adapter %d is nil", i)
		}
	}
	manager := NewManager()
	if orNewManager(nil) == nil {
		t.Fatal("nil manager fallback is nil")
	}
	if orNewManager(manager) != manager {
		t.Fatal("orNewManager replaced a non-nil manager")
	}
}
