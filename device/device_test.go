package device

import (
	"context"
	"errors"
	"reflect"
	"testing"

	publicsystem "github.com/chuccp/go-view/system"
)

type fakeProbeSource struct {
	batteryFn                     func() (BatteryStatus, error)
	wifiFn                        func() (WiFiStatus, error)
	bluetoothFn                   func() (BluetoothStatus, error)
	camerasFn                     func() ([]MediaDevice, error)
	microphonesFn                 func() ([]MediaDevice, error)
	audioOutputsFn                func() ([]MediaDevice, error)
	cameraPermissionFn            func() (PermissionState, error)
	microphonePermissionFn        func() (PermissionState, error)
	requestCameraPermissionFn     func(context.Context) (PermissionState, error)
	requestMicrophonePermissionFn func(context.Context) (PermissionState, error)
	systemFn                      func() publicsystem.SystemInfo
	networkFn                     func() publicsystem.NetworkStatus
}

func (f *fakeProbeSource) Battery() (BatteryStatus, error) {
	if f.batteryFn == nil {
		return BatteryStatus{}, nil
	}
	return f.batteryFn()
}

func (f *fakeProbeSource) WiFi() (WiFiStatus, error) {
	if f.wifiFn == nil {
		return WiFiStatus{}, nil
	}
	return f.wifiFn()
}

func (f *fakeProbeSource) Bluetooth() (BluetoothStatus, error) {
	if f.bluetoothFn == nil {
		return BluetoothStatus{}, nil
	}
	return f.bluetoothFn()
}

func (f *fakeProbeSource) Cameras() ([]MediaDevice, error) {
	if f.camerasFn == nil {
		return nil, nil
	}
	return f.camerasFn()
}

func (f *fakeProbeSource) Microphones() ([]MediaDevice, error) {
	if f.microphonesFn == nil {
		return nil, nil
	}
	return f.microphonesFn()
}

func (f *fakeProbeSource) AudioOutputs() ([]MediaDevice, error) {
	if f.audioOutputsFn == nil {
		return nil, nil
	}
	return f.audioOutputsFn()
}

func (f *fakeProbeSource) CameraPermission() (PermissionState, error) {
	if f.cameraPermissionFn == nil {
		return PermissionUnknown, nil
	}
	return f.cameraPermissionFn()
}

func (f *fakeProbeSource) MicrophonePermission() (PermissionState, error) {
	if f.microphonePermissionFn == nil {
		return PermissionUnknown, nil
	}
	return f.microphonePermissionFn()
}

func (f *fakeProbeSource) RequestCameraPermission(ctx context.Context) (PermissionState, error) {
	if f.requestCameraPermissionFn == nil {
		return PermissionUnknown, nil
	}
	return f.requestCameraPermissionFn(ctx)
}

func (f *fakeProbeSource) RequestMicrophonePermission(ctx context.Context) (PermissionState, error) {
	if f.requestMicrophonePermissionFn == nil {
		return PermissionUnknown, nil
	}
	return f.requestMicrophonePermissionFn(ctx)
}

func (f *fakeProbeSource) System() publicsystem.SystemInfo {
	if f.systemFn == nil {
		return publicsystem.SystemInfo{}
	}
	return f.systemFn()
}

func (f *fakeProbeSource) Network() publicsystem.NetworkStatus {
	if f.networkFn == nil {
		return publicsystem.NetworkStatus{}
	}
	return f.networkFn()
}

func TestManagerSnapshotAggregates(t *testing.T) {
	source := &fakeProbeSource{
		batteryFn: func() (BatteryStatus, error) {
			return BatteryStatus{Present: true, Percent: 50}, nil
		},
		wifiFn: func() (WiFiStatus, error) {
			return WiFiStatus{Supported: true, SSID: "office"}, nil
		},
		bluetoothFn: func() (BluetoothStatus, error) {
			return BluetoothStatus{Supported: true, Enabled: true}, nil
		},
		systemFn: func() publicsystem.SystemInfo {
			return publicsystem.SystemInfo{GOOS: "test-os", CPUCount: 4}
		},
		networkFn: func() publicsystem.NetworkStatus {
			return publicsystem.NetworkStatus{Connected: true}
		},
	}
	snapshot := (&Manager{source: source}).Snapshot()
	if snapshot.System.GOOS != "test-os" || !snapshot.Network.Connected {
		t.Fatalf("snapshot host = %+v / %+v", snapshot.System, snapshot.Network)
	}
	if snapshot.Battery == nil || snapshot.Battery.Percent != 50 {
		t.Fatalf("snapshot battery = %+v", snapshot.Battery)
	}
	if snapshot.WiFi.SSID != "office" || !snapshot.Bluetooth.Enabled {
		t.Fatalf("snapshot devices = %+v / %+v", snapshot.WiFi, snapshot.Bluetooth)
	}
	if len(snapshot.Errors) != 0 {
		t.Fatalf("snapshot errors = %v", snapshot.Errors)
	}
}

func TestManagerSnapshotReportsPartialErrors(t *testing.T) {
	boom := errors.New("boom")
	source := &fakeProbeSource{
		batteryFn:   func() (BatteryStatus, error) { return BatteryStatus{}, boom },
		wifiFn:      func() (WiFiStatus, error) { return WiFiStatus{}, boom },
		bluetoothFn: func() (BluetoothStatus, error) { return BluetoothStatus{}, boom },
	}
	snapshot := (&Manager{source: source}).Snapshot()
	want := map[string]string{"battery": "boom", "wifi": "boom", "bluetooth": "boom"}
	if !reflect.DeepEqual(snapshot.Errors, want) {
		t.Fatalf("errors = %v, want %v", snapshot.Errors, want)
	}
	if snapshot.Battery != nil {
		t.Fatalf("battery = %+v", snapshot.Battery)
	}
}

func TestManagerDelegatesPermissions(t *testing.T) {
	ctx := context.Background()
	seen := make([]string, 0, 4)
	source := &fakeProbeSource{
		cameraPermissionFn: func() (PermissionState, error) {
			seen = append(seen, "camera-permission")
			return PermissionGranted, nil
		},
		microphonePermissionFn: func() (PermissionState, error) {
			seen = append(seen, "microphone-permission")
			return PermissionDenied, nil
		},
		requestCameraPermissionFn: func(context.Context) (PermissionState, error) {
			seen = append(seen, "camera-request")
			return PermissionGranted, nil
		},
		requestMicrophonePermissionFn: func(context.Context) (PermissionState, error) {
			seen = append(seen, "microphone-request")
			return PermissionRestricted, nil
		},
	}
	manager := &Manager{source: source}
	if state, err := manager.CameraPermission(); err != nil || state != PermissionGranted {
		t.Fatalf("CameraPermission = %v, %v", state, err)
	}
	if state, err := manager.MicrophonePermission(); err != nil || state != PermissionDenied {
		t.Fatalf("MicrophonePermission = %v, %v", state, err)
	}
	if state, err := manager.RequestCameraPermission(ctx); err != nil || state != PermissionGranted {
		t.Fatalf("RequestCameraPermission = %v, %v", state, err)
	}
	if state, err := manager.RequestMicrophonePermission(ctx); err != nil || state != PermissionRestricted {
		t.Fatalf("RequestMicrophonePermission = %v, %v", state, err)
	}
	want := []string{"camera-permission", "microphone-permission", "camera-request", "microphone-request"}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("calls = %v, want %v", seen, want)
	}
}
