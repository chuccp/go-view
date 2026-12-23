//go:build windows

package device

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

type systemPowerStatus struct {
	ACLineStatus        uint8
	BatteryFlag         uint8
	BatteryLifePercent  uint8
	SystemStatusFlag    uint8
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

var getPower = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

func ProbeBattery() (BatteryReading, error) {
	var status systemPowerStatus
	if ret, _, _ := getPower.Call(uintptr(unsafe.Pointer(&status))); ret == 0 {
		return BatteryReading{}, fmt.Errorf("device: GetSystemPowerStatus failed")
	}
	if status.BatteryFlag&0x80 != 0 || status.BatteryLifePercent == 255 {
		return BatteryReading{}, errNoBattery
	}
	result := BatteryReading{
		Present:     true,
		Percent:     int(status.BatteryLifePercent),
		Charging:    status.BatteryFlag&0x08 != 0,
		PowerSource: "battery",
	}
	if status.ACLineStatus == 1 {
		result.PowerSource = "ac"
	}
	if status.BatteryLifeTime != 0xffffffff {
		result.TimeRemaining = time.Duration(status.BatteryLifeTime) * time.Second
	}
	return result, nil
}
