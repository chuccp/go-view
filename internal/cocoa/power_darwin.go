//go:build darwin

package cocoa

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	_ system.PowerBackend = (*Platform)(nil)

	powerOnce sync.Once
	powerErr  error

	ioAssertionCreate  func(uintptr, uint32, uintptr, *uint32) int32
	ioAssertionRelease func(uint32) int32
	powerCFCreate      func(uintptr, unsafe.Pointer, uint32) uintptr
	powerCFRelease     func(uintptr)
	secondsIdle        func(uint32, uint32) float64
)

func ensurePowerRuntime() error {
	powerOnce.Do(func() {
		iokit, err := purego.Dlopen(
			"/System/Library/Frameworks/IOKit.framework/IOKit",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			powerErr = err
			return
		}
		cf, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			powerErr = err
			return
		}
		register := func(target any, lib uintptr, name string) {
			if powerErr != nil {
				return
			}
			symbol, err := purego.Dlsym(lib, name)
			if err != nil {
				powerErr = err
				return
			}
			purego.RegisterFunc(target, symbol)
		}
		register(&ioAssertionCreate, iokit, "IOPMAssertionCreateWithName")
		register(&ioAssertionRelease, iokit, "IOPMAssertionRelease")
		register(&powerCFCreate, cf, "CFStringCreateWithCString")
		register(&powerCFRelease, cf, "CFRelease")
		if err := ensureGraphicsRuntime(); err != nil {
			powerErr = err
			return
		}
		symbol, err := purego.Dlsym(
			coreGraphicsLib,
			"CGEventSourceSecondsSinceLastEventType",
		)
		if err != nil {
			powerErr = err
			return
		}
		purego.RegisterFunc(&secondsIdle, symbol)
	})
	return powerErr
}

// KeepAwake creates an IOPM assertion until the returned release is called.
func (p *Platform) KeepAwake(reason string, keepDisplayOn bool) (func(), error) {
	if err := ensurePowerRuntime(); err != nil {
		return nil, err
	}
	assertionType := "PreventUserIdleSystemSleep"
	if keepDisplayOn {
		assertionType = "PreventUserIdleDisplaySleep"
	}
	name, err := powerCFString(reason)
	if err != nil {
		return nil, err
	}
	defer powerCFRelease(name)
	typeRef, err := powerCFString(assertionType)
	if err != nil {
		return nil, err
	}
	defer powerCFRelease(typeRef)
	var id uint32
	if status := ioAssertionCreate(typeRef, 255, name, &id); status != 0 {
		return nil, errors.New("goview: IOPMAssertionCreateWithName failed")
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			ioAssertionRelease(id)
		})
	}, nil
}

// IsOnBattery reports the current macOS power source.
func (p *Platform) IsOnBattery() bool {
	output, err := exec.Command("pmset", "-g", "batt").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(output), "Battery Power")
}

// IdleTime reports seconds since the last combined-session input.
func (p *Platform) IdleTime() time.Duration {
	if ensurePowerRuntime() != nil || secondsIdle == nil {
		return 0
	}
	seconds := secondsIdle(0, ^uint32(0))
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

// SetPowerEventHandler installs NSWorkspace and lock-screen observers once.
func (p *Platform) SetPowerEventHandler(handler func(system.PowerEvent)) bool {
	if p == nil {
		return false
	}
	p.powerHandler = handler
	if len(p.powerTokens) > 0 {
		return true
	}
	workspaceCenter := objc.ID(objc.GetClass("NSWorkspace")).
		Send(selector("sharedWorkspace")).
		Send(selector("notificationCenter"))
	p.observePower(
		workspaceCenter,
		"NSWorkspaceWillSleepNotification",
		system.PowerEventSuspend,
	)
	p.observePower(
		workspaceCenter,
		"NSWorkspaceDidWakeNotification",
		system.PowerEventResume,
	)
	distributed := objc.ID(objc.GetClass("NSDistributedNotificationCenter")).
		Send(selector("defaultCenter"))
	p.observePower(distributed, "com.apple.screenIsLocked", system.PowerEventLock)
	p.observePower(distributed, "com.apple.screenIsUnlocked", system.PowerEventUnlock)
	return true
}

func (p *Platform) observePower(center objc.ID, name string, event system.PowerEvent) {
	if center == 0 {
		return
	}
	block := objc.NewBlock(func(objc.Block, objc.ID) {
		if p != nil && p.powerHandler != nil {
			p.powerHandler(event)
		}
	})
	token := center.Send(
		selector("addObserverForName:object:queue:usingBlock:"),
		nsString(name),
		objc.ID(0),
		objc.ID(0),
		block,
	)
	block.Release()
	if token != 0 {
		p.powerTokens = append(p.powerTokens, retain(token))
	}
}

func (p *Platform) clearPowerObservers() {
	if p == nil || len(p.powerTokens) == 0 {
		return
	}
	workspaceCenter := objc.ID(objc.GetClass("NSWorkspace")).
		Send(selector("sharedWorkspace")).
		Send(selector("notificationCenter"))
	distributed := objc.ID(objc.GetClass("NSDistributedNotificationCenter")).
		Send(selector("defaultCenter"))
	for _, token := range p.powerTokens {
		workspaceCenter.Send(selector("removeObserver:"), token)
		distributed.Send(selector("removeObserver:"), token)
		autorelease(token)
	}
	p.powerTokens = nil
	p.powerHandler = nil
}

func powerCFString(value string) (uintptr, error) {
	bytes := append([]byte(value), 0)
	ref := powerCFCreate(0, unsafe.Pointer(&bytes[0]), 0x08000100)
	if ref == 0 {
		return 0, errors.New("goview: CFStringCreateWithCString failed")
	}
	return ref, nil
}
