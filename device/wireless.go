package device

import internaldevice "github.com/chuccp/go-view/internal/device"

// WiFi returns the current Wi-Fi state.
func WiFi() (WiFiStatus, error) {
	reading, err := internaldevice.ProbeWiFi()
	if err != nil {
		return WiFiStatus{}, err
	}
	return convertWiFi(reading), nil
}

// Bluetooth returns the current Bluetooth controller state.
func Bluetooth() (BluetoothStatus, error) {
	reading, err := internaldevice.ProbeBluetooth()
	if err != nil {
		return BluetoothStatus{}, err
	}
	return convertBluetooth(reading), nil
}
