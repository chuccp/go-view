//go:build darwin

package device

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	iokitOnce sync.Once
	iokitErr  error

	ioPSCopyPowerSourcesInfo      func() uintptr
	ioPSCopyPowerSourcesList      func(uintptr) uintptr
	iopsGetPowerSourceDescription func(uintptr, uintptr) uintptr
	cfArrayGetCount               func(uintptr) int64
	cfArrayGetValueAtIndex        func(uintptr, int64) uintptr
	cfDictionaryGetValue          func(uintptr, uintptr) uintptr
	cfGetTypeID                   func(uintptr) uintptr
	cfNumberGetTypeID             func() uintptr
	cfBooleanGetTypeID            func() uintptr
	cfStringGetTypeID             func() uintptr
	cfNumberGetValue              func(uintptr, int32, unsafe.Pointer) bool
	cfBooleanGetValue             func(uintptr) int32
	cfStringGetCString            func(uintptr, *byte, int64, uint32) bool
	cfStringCreateWithCString     func(uintptr, unsafe.Pointer, uint32) uintptr
	cfRelease                     func(uintptr)
)

func loadIOKit() error {
	iokitOnce.Do(func() {
		iokit, err := purego.Dlopen(
			"/System/Library/Frameworks/IOKit.framework/IOKit",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			iokitErr = err
			return
		}
		cf, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			iokitErr = err
			return
		}
		register := func(target any, lib uintptr, name string) error {
			return registerSymbol(target, lib, name)
		}
		for _, item := range []struct {
			target any
			lib    uintptr
			name   string
		}{
			{&ioPSCopyPowerSourcesInfo, iokit, "IOPSCopyPowerSourcesInfo"},
			{&ioPSCopyPowerSourcesList, iokit, "IOPSCopyPowerSourcesList"},
			{&iopsGetPowerSourceDescription, iokit, "IOPSGetPowerSourceDescription"},
			{&cfArrayGetCount, cf, "CFArrayGetCount"},
			{&cfArrayGetValueAtIndex, cf, "CFArrayGetValueAtIndex"},
			{&cfDictionaryGetValue, cf, "CFDictionaryGetValue"},
			{&cfGetTypeID, cf, "CFGetTypeID"},
			{&cfNumberGetTypeID, cf, "CFNumberGetTypeID"},
			{&cfBooleanGetTypeID, cf, "CFBooleanGetTypeID"},
			{&cfStringGetTypeID, cf, "CFStringGetTypeID"},
			{&cfNumberGetValue, cf, "CFNumberGetValue"},
			{&cfBooleanGetValue, cf, "CFBooleanGetValue"},
			{&cfStringGetCString, cf, "CFStringGetCString"},
			{&cfStringCreateWithCString, cf, "CFStringCreateWithCString"},
			{&cfRelease, cf, "CFRelease"},
		} {
			if iokitErr = register(item.target, item.lib, item.name); iokitErr != nil {
				return
			}
		}
	})
	return iokitErr
}

func registerSymbol(target any, lib uintptr, name string) error {
	symbol, err := purego.Dlsym(lib, name)
	if err != nil {
		return err
	}
	purego.RegisterFunc(target, symbol)
	return nil
}

func ProbeBattery() (BatteryReading, error) {
	if err := loadIOKit(); err != nil {
		return BatteryReading{}, fmt.Errorf("device: load IOKit: %w", err)
	}
	info := ioPSCopyPowerSourcesInfo()
	if info == 0 {
		return BatteryReading{}, errNoBattery
	}
	defer cfRelease(info)
	list := ioPSCopyPowerSourcesList(info)
	if list == 0 {
		return BatteryReading{}, errNoBattery
	}
	defer cfRelease(list)
	count := cfArrayGetCount(list)
	for i := int64(0); i < count; i++ {
		source := cfArrayGetValueAtIndex(list, i)
		description := iopsGetPowerSourceDescription(info, source)
		if description == 0 {
			continue
		}
		if stringValue(dictionaryValue(description, "Type")) != "InternalBattery" {
			continue
		}
		current := int32Value(dictionaryValue(description, "Current Capacity"))
		max := int32Value(dictionaryValue(description, "Max Capacity"))
		status := BatteryReading{
			Present:     true,
			Charging:    boolValue(dictionaryValue(description, "Is Charging")),
			PowerSource: "battery",
		}
		if max > 0 {
			status.Percent = int(float64(current) / float64(max) * 100)
		}
		if stringValue(dictionaryValue(description, "Power Source State")) == "AC Power" {
			status.PowerSource = "ac"
		}
		if minutes := int32Value(dictionaryValue(description, "Time to Empty")); minutes > 0 {
			status.TimeRemaining = time.Duration(minutes) * time.Minute
		}
		if minutes := int32Value(dictionaryValue(description, "Time to Full Charge")); minutes > 0 {
			status.TimeToFull = time.Duration(minutes) * time.Minute
		}
		return status, nil
	}
	return BatteryReading{}, errNoBattery
}

func dictionaryValue(dict uintptr, key string) uintptr {
	keyBytes := append([]byte(key), 0)
	stringRef := cfStringCreateWithCString(0, unsafe.Pointer(&keyBytes[0]), 0x08000100)
	if stringRef == 0 {
		return 0
	}
	defer cfRelease(stringRef)
	return cfDictionaryGetValue(dict, stringRef)
}

func stringValue(value uintptr) string {
	if value == 0 || cfGetTypeID(value) != cfStringGetTypeID() {
		return ""
	}
	var buffer [128]byte
	if !cfStringGetCString(value, &buffer[0], int64(len(buffer)), 0x08000100) {
		return ""
	}
	for i, b := range buffer {
		if b == 0 {
			return string(buffer[:i])
		}
	}
	return ""
}

func int32Value(value uintptr) int32 {
	if value == 0 || cfGetTypeID(value) != cfNumberGetTypeID() {
		return 0
	}
	var result int32
	cfNumberGetValue(value, 3, unsafe.Pointer(&result))
	return result
}

func boolValue(value uintptr) bool {
	return value != 0 && cfGetTypeID(value) == cfBooleanGetTypeID() && cfBooleanGetValue(value) != 0
}
