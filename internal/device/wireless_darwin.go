//go:build darwin

package device

import (
	"errors"
	"os/exec"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

var (
	wirelessOnce sync.Once
	wirelessErr  error
)

func ensureWireless() error {
	wirelessOnce.Do(func() {
		if _, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreWLAN.framework/CoreWLAN",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		); err != nil {
			wirelessErr = err
			return
		}
	})
	return wirelessErr
}

func ProbeWiFi() (WiFiReading, error) {
	if err := ensureWireless(); err != nil {
		return WiFiReading{}, err
	}
	clientClass := objc.GetClass("CWWiFiClient")
	if clientClass == 0 {
		return WiFiReading{}, errors.New("device: CoreWLAN is unavailable")
	}
	sharedSelector := wirelessSelector("sharedWiFiClient")
	if objc.Send[bool](objc.ID(clientClass), wirelessSelector("respondsToSelector:"), sharedSelector) == false {
		return WiFiReading{}, errors.New("device: CWWiFiClient.sharedWiFiClient is unavailable")
	}
	client := objc.ID(clientClass).Send(sharedSelector)
	if client == 0 {
		return WiFiReading{}, errors.New("device: CWWiFiClient unavailable")
	}
	iface := client.Send(wirelessSelector("interface"))
	if iface == 0 {
		return WiFiReading{Supported: false}, nil
	}
	return WiFiReading{
		Supported: true,
		Enabled:   objc.Send[bool](iface, wirelessSelector("powerOn")),
		Connected: iface.Send(wirelessSelector("serviceActive")) != 0 &&
			iface.Send(wirelessSelector("ssid")) != 0,
		SSID:           wirelessString(iface.Send(wirelessSelector("ssid"))),
		SignalStrength: int(objc.Send[int64](iface, wirelessSelector("rssiValue"))),
		InterfaceName:  wirelessString(iface.Send(wirelessSelector("interfaceName"))),
	}, nil
}

func ProbeBluetooth() (BluetoothReading, error) {
	if err := ensureWireless(); err != nil {
		return BluetoothReading{}, err
	}
	output, err := exec.Command(
		"defaults",
		"read",
		"/Library/Preferences/com.apple.Bluetooth",
		"ControllerPowerState",
	).Output()
	if err != nil {
		return BluetoothReading{Supported: true}, nil
	}
	value := strings.TrimSpace(string(output))
	return BluetoothReading{
		Supported: true,
		Enabled:   value == "1" || strings.EqualFold(value, "true"),
	}, nil
}

func wirelessString(value objc.ID) string {
	if value == 0 {
		return ""
	}
	return cstrings.NSStringToString(value)
}

var wirelessSelectors sync.Map

func wirelessSelector(name string) objc.SEL {
	if value, ok := wirelessSelectors.Load(name); ok {
		return value.(objc.SEL)
	}
	selector := objc.RegisterName(name)
	wirelessSelectors.Store(name, selector)
	return selector
}
