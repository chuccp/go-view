//go:build !darwin && !windows && !linux

package device

func ProbeBattery() (BatteryReading, error) {
	return BatteryReading{}, errNoBattery
}
