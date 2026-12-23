package system

import (
	"time"
)

// PowerEvent identifies a desktop power or session transition.
type PowerEvent uint8

const (
	PowerEventSuspend PowerEvent = iota
	PowerEventResume
	PowerEventLock
	PowerEventUnlock
)

// PowerBackend exposes sleep inhibition and power state.
type PowerBackend interface {
	KeepAwake(reason string, keepDisplayOn bool) (release func(), err error)
	IsOnBattery() bool
	IdleTime() time.Duration
	SetPowerEventHandler(handler func(PowerEvent)) bool
}
