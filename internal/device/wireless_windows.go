//go:build windows

package device

import (
	"os/exec"
	"strconv"
	"strings"
)

func ProbeWiFi() (WiFiReading, error) {
	output, err := exec.Command("netsh", "wlan", "show", "interfaces").Output()
	if err != nil {
		return WiFiReading{}, err
	}
	status := WiFiReading{}
	text := string(output)
	if !strings.Contains(text, "Wireless LAN adapter") &&
		!strings.Contains(strings.ToLower(text), "wireless") {
		return status, nil
	}
	status.Supported = true
	for _, line := range strings.Split(text, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(strings.ToLower(parts[0]))
		value := strings.TrimSpace(parts[1])
		switch {
		case key == "state":
			status.Enabled = true
			status.Connected = strings.EqualFold(value, "connected")
		case key == "ssid":
			status.SSID = value
		case key == "signal":
			signal := strings.TrimSuffix(value, "%")
			status.SignalStrength, _ = strconv.Atoi(strings.TrimSpace(signal))
		case key == "name":
			status.InterfaceName = value
		}
	}
	return status, nil
}

func ProbeBluetooth() (BluetoothReading, error) {
	output, err := exec.Command(
		"powershell",
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		"(Get-PnpDevice -Class Bluetooth -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'OK' }).Count",
	).Output()
	if err != nil {
		return BluetoothReading{}, err
	}
	count, _ := strconv.Atoi(strings.TrimSpace(string(output)))
	return BluetoothReading{Supported: count > 0, Enabled: count > 0}, nil
}
