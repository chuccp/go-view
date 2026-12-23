package device

import (
	"os"
	"testing"
)

func TestDeviceSmoke(t *testing.T) {
	if os.Getenv("GOUI_DEVICE_SMOKE") == "" {
		t.Skip("set GOUI_DEVICE_SMOKE=1 to query native system status")
	}
	manager := NewManager()
	t.Logf("system = %+v", manager.System())
	battery, batteryErr := manager.Battery()
	t.Logf("battery = %+v err=%v", battery, batteryErr)
	wifi, wifiErr := manager.WiFi()
	t.Logf("wifi = %+v err=%v", wifi, wifiErr)
	bluetooth, bluetoothErr := manager.Bluetooth()
	t.Logf("bluetooth = %+v err=%v", bluetooth, bluetoothErr)
	cameras, cameraErr := manager.Cameras()
	t.Logf("cameras = %+v err=%v", cameras, cameraErr)
	microphones, microphoneErr := manager.Microphones()
	t.Logf("microphones = %+v err=%v", microphones, microphoneErr)
	outputs, outputErr := manager.AudioOutputs()
	t.Logf("audio outputs = %+v err=%v", outputs, outputErr)
}
