//go:build !darwin && !linux && !windows

package device

func ProbeWiFi() (WiFiReading, error) {
	return WiFiReading{}, unsupportedError("device: Wi-Fi status unsupported")
}

func ProbeBluetooth() (BluetoothReading, error) {
	return BluetoothReading{}, unsupportedError("device: Bluetooth status unsupported")
}
