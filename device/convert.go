package device

import internaldevice "github.com/chuccp/go-view/internal/device"

func convertBattery(reading internaldevice.BatteryReading) BatteryStatus {
	return normalizeBattery(BatteryStatus{
		Present:       reading.Present,
		Percent:       reading.Percent,
		Charging:      reading.Charging,
		Full:          reading.Full,
		PowerSource:   PowerSource(reading.PowerSource),
		TimeRemaining: reading.TimeRemaining,
		TimeToFull:    reading.TimeToFull,
	})
}

func convertWiFi(reading internaldevice.WiFiReading) WiFiStatus {
	return WiFiStatus{
		Supported:      reading.Supported,
		Enabled:        reading.Enabled,
		Connected:      reading.Connected,
		SSID:           reading.SSID,
		SignalStrength: reading.SignalStrength,
		InterfaceName:  reading.InterfaceName,
	}
}

func convertBluetooth(reading internaldevice.BluetoothReading) BluetoothStatus {
	return BluetoothStatus{Supported: reading.Supported, Enabled: reading.Enabled}
}

func convertMediaDevice(reading internaldevice.MediaReading) MediaDevice {
	return MediaDevice{
		ID:           reading.ID,
		Name:         reading.Name,
		Manufacturer: reading.Manufacturer,
		Kind:         MediaDeviceKind(reading.Kind),
		Default:      reading.Default,
	}
}

func convertPermission(state internaldevice.PermissionReading) PermissionState {
	return PermissionState(state)
}
