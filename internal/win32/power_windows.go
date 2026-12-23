//go:build windows

package win32

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	wmPowerBroadcast  = 0x0218
	wmWTSessionChange = 0x02B1

	pbtAPMSuspend         = 0x0004
	pbtAPMResumeSuspend   = 0x0007
	pbtAPMResumeAutomatic = 0x0012
	wtsSessionLock        = 0x0007
	wtsSessionUnlock      = 0x0008

	esSystemRequired  = 0x00000001
	esDisplayRequired = 0x00000002
	esContinuous      = 0x80000000
)

type lastInputInfo struct {
	size uint32
	time uint32
}

type powerSystemStatus struct {
	ACLineStatus        uint8
	BatteryFlag         uint8
	BatteryLifePercent  uint8
	SystemStatusFlag    uint8
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

var (
	kernelPower = syscall.NewLazyDLL("kernel32.dll")
	wtsapi32    = syscall.NewLazyDLL("wtsapi32.dll")

	procSetThreadExecutionState = kernelPower.NewProc("SetThreadExecutionState")
	procGetSystemPowerStatus    = kernelPower.NewProc("GetSystemPowerStatus")
	procGetLastInputInfo        = user32.NewProc("GetLastInputInfo")
	procGetTickCount64          = kernelPower.NewProc("GetTickCount64")
	procWTSRegisterSession      = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnregisterSession    = wtsapi32.NewProc("WTSUnregisterSessionNotification")
)

var _ system.PowerBackend = (*Platform)(nil)

// KeepAwake maintains a reference-counted execution state request.
func (p *Platform) KeepAwake(_ string, keepDisplayOn bool) (func(), error) {
	if p == nil {
		return nil, errors.New("goview: nil Windows power backend")
	}
	p.powerMu.Lock()
	p.awakeSystem++
	if keepDisplayOn {
		p.awakeDisplay++
	}
	updateExecutionState(p.awakeSystem, p.awakeDisplay)
	p.powerMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.powerMu.Lock()
			if p.awakeSystem > 0 {
				p.awakeSystem--
			}
			if keepDisplayOn && p.awakeDisplay > 0 {
				p.awakeDisplay--
			}
			updateExecutionState(p.awakeSystem, p.awakeDisplay)
			p.powerMu.Unlock()
		})
	}, nil
}

func updateExecutionState(systemCount, displayCount int) {
	flags := uintptr(esContinuous)
	if systemCount > 0 || displayCount > 0 {
		flags |= esSystemRequired
	}
	if displayCount > 0 {
		flags |= esDisplayRequired
	}
	procSetThreadExecutionState.Call(flags)
}

// IsOnBattery reports the current Windows power source.
func (p *Platform) IsOnBattery() bool {
	var status powerSystemStatus
	if result, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&status))); result == 0 {
		return false
	}
	return status.ACLineStatus == 0 && status.BatteryFlag != 128
}

// IdleTime reports milliseconds since the last system input.
func (p *Platform) IdleTime() time.Duration {
	info := lastInputInfo{size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	if result, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); result == 0 {
		return 0
	}
	tick, _, _ := procGetTickCount64.Call()
	current := uint32(tick)
	return time.Duration(current-info.time) * time.Millisecond
}

// SetPowerEventHandler stores the application power callback.
func (p *Platform) SetPowerEventHandler(handler func(system.PowerEvent)) bool {
	if p == nil {
		return false
	}
	p.powerMu.Lock()
	p.powerHandler = handler
	p.powerMu.Unlock()
	return true
}

func (p *Platform) dispatchPowerMessage(wParam uintptr) {
	switch wParam {
	case pbtAPMSuspend:
		p.dispatchPower(system.PowerEventSuspend)
	case pbtAPMResumeSuspend, pbtAPMResumeAutomatic:
		p.dispatchPower(system.PowerEventResume)
	}
}

func (p *Platform) dispatchSessionChange(wParam uintptr) {
	switch wParam {
	case wtsSessionLock:
		p.dispatchPower(system.PowerEventLock)
	case wtsSessionUnlock:
		p.dispatchPower(system.PowerEventUnlock)
	}
}

func (p *Platform) dispatchPower(event system.PowerEvent) {
	if p == nil {
		return
	}
	p.powerMu.Lock()
	handler := p.powerHandler
	p.powerMu.Unlock()
	if handler != nil {
		handler(event)
	}
}

func registerSessionNotification(hwnd uintptr) bool {
	if err := procWTSRegisterSession.Find(); err != nil {
		return false
	}
	result, _, _ := procWTSRegisterSession.Call(hwnd, 0)
	return result != 0
}

func unregisterSessionNotification(hwnd uintptr) {
	if err := procWTSUnregisterSession.Find(); err != nil {
		return
	}
	procWTSUnregisterSession.Call(hwnd)
}
