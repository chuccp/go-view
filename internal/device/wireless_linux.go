//go:build linux

package device

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func ProbeWiFi() (WiFiReading, error) {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return WiFiReading{}, err
	}
	status := WiFiReading{}
	for _, entry := range entries {
		name := entry.Name()
		if _, err := os.Stat(filepath.Join("/sys/class/net", name, "wireless")); err != nil {
			continue
		}
		status.Supported = true
		status.Enabled = true
		status.InterfaceName = name
		if state := readText(filepath.Join("/sys/class/net", name, "operstate")); state == "up" {
			status.Connected = true
		}
		break
	}
	if !status.Supported {
		return status, nil
	}
	if data, err := os.ReadFile("/proc/net/wireless"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(line, status.InterfaceName+":") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 4 {
				if quality, err := strconv.ParseFloat(strings.TrimSuffix(fields[2], "."), 64); err == nil {
					status.SignalStrength = int(quality)
				}
			}
		}
	}
	return status, nil
}

func ProbeBluetooth() (BluetoothReading, error) {
	entries, err := filepath.Glob("/sys/class/bluetooth/hci*")
	if err != nil {
		return BluetoothReading{}, err
	}
	return BluetoothReading{Supported: len(entries) > 0, Enabled: len(entries) > 0}, nil
}
