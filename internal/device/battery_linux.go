//go:build linux

package device

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func ProbeBattery() (BatteryReading, error) {
	directories, err := filepath.Glob("/sys/class/power_supply/BAT*")
	if err != nil {
		return BatteryReading{}, err
	}
	for _, dir := range directories {
		typeFile := readText(filepath.Join(dir, "type"))
		if typeFile != "" && !strings.EqualFold(typeFile, "battery") {
			continue
		}
		capacity, err := readInt(filepath.Join(dir, "capacity"))
		if err != nil {
			continue
		}
		state := readText(filepath.Join(dir, "status"))
		result := BatteryReading{
			Present:     true,
			Percent:     int(capacity),
			Charging:    strings.EqualFold(state, "charging"),
			PowerSource: "battery",
		}
		if strings.EqualFold(state, "full") {
			result.Full = true
			result.PowerSource = "ac"
		}
		if strings.EqualFold(state, "charging") {
			result.PowerSource = "ac"
		}
		result.TimeRemaining, result.TimeToFull = batteryTimes(dir, state)
		return result, nil
	}
	return BatteryReading{}, errNoBattery
}

func batteryTimes(dir, state string) (remaining, full time.Duration) {
	energy, energyErr := readInt(filepath.Join(dir, "energy_now"))
	power, powerErr := readInt(filepath.Join(dir, "power_now"))
	if energyErr != nil || powerErr != nil {
		energy, energyErr = readInt(filepath.Join(dir, "charge_now"))
		power, powerErr = readInt(filepath.Join(dir, "current_now"))
		if energyErr != nil || powerErr != nil {
			return 0, 0
		}
	}
	if energy <= 0 || power <= 0 {
		return 0, 0
	}
	seconds := int64(float64(energy) / float64(power) * 3600)
	duration := time.Duration(seconds) * time.Second
	if strings.EqualFold(state, "charging") {
		return 0, duration
	}
	return duration, 0
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func readInt(path string) (int64, error) {
	text := readText(path)
	if text == "" {
		return 0, fmt.Errorf("missing %s", path)
	}
	return strconv.ParseInt(text, 10, 64)
}
