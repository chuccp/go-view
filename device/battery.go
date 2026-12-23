package device

import internaldevice "github.com/chuccp/go-view/internal/device"

// Battery returns the current battery status.
func Battery() (BatteryStatus, error) {
	reading, err := internaldevice.ProbeBattery()
	if err != nil {
		return BatteryStatus{}, err
	}
	return convertBattery(reading), nil
}

func normalizeBattery(status BatteryStatus) BatteryStatus {
	if status.Percent < 0 {
		status.Percent = 0
	}
	if status.Percent > 100 {
		status.Percent = 100
	}
	if status.Percent == 100 {
		status.Full = true
		if status.PowerSource != PowerSourceAC {
			status.PowerSource = PowerSourceAC
		}
	}
	if status.PowerSource == "" {
		status.PowerSource = PowerSourceUnknown
	}
	return status
}
