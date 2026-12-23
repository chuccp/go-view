package system

import (
	"errors"
	"testing"
	"time"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

type fakePowerBackend struct {
	onBattery   bool
	idle        time.Duration
	uiThread    bool
	unsupported bool
	handler     func(PowerEvent)
	keepAwake   int
	keepErr     error
	setHandler  bool
}

func (b *fakePowerBackend) Supported() bool { return !b.unsupported }

func (b *fakePowerBackend) KeepAwake(string, bool) (func(), error) {
	if b.keepErr != nil {
		return nil, b.keepErr
	}
	b.keepAwake++
	return func() { b.keepAwake-- }, nil
}

func (b *fakePowerBackend) IsOnBattery() bool { return b.onBattery }

func (b *fakePowerBackend) IdleTime() time.Duration { return b.idle }

func (b *fakePowerBackend) SetPowerEventHandler(handler func(PowerEvent)) bool {
	b.handler = handler
	b.setHandler = true
	return true
}

func (b *fakePowerBackend) IsUIThread() bool { return b.uiThread }

func TestPowerManagerNilBackend(t *testing.T) {
	manager := NewPowerManager(nil)
	if manager.Supported() || manager.IsOnBattery() || manager.IdleTime() != 0 {
		t.Fatal("nil backend reported power support")
	}
	if _, err := manager.KeepAwake("test", false); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("KeepAwake error = %v", err)
	}
}

func TestPowerManagerUIThreadRequirement(t *testing.T) {
	backend := &fakePowerBackend{uiThread: false}
	manager := NewPowerManager(backend)
	if _, err := manager.KeepAwake("test", false); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("KeepAwake error = %v", err)
	}
	if backend.keepAwake != 0 {
		t.Fatal("off-thread KeepAwake reached the backend")
	}
	unsupported := NewPowerManager(&fakePowerBackend{uiThread: false, unsupported: true})
	if _, err := unsupported.KeepAwake("test", false); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("off-thread unsupported error = %v", err)
	}
	supported := &fakePowerBackend{unsupported: true}
	if NewPowerManager(supported).Supported() {
		t.Fatal("unsupported backend reported support")
	}
}

func TestPowerManagerStateAndEvents(t *testing.T) {
	backend := &fakePowerBackend{onBattery: true, idle: 3 * time.Second, uiThread: true}
	manager := NewPowerManager(backend)
	if !manager.Supported() || !manager.IsOnBattery() || manager.IdleTime() != 3*time.Second {
		t.Fatalf("power state = supported:%v battery:%v idle:%v",
			manager.Supported(), manager.IsOnBattery(), manager.IdleTime())
	}
	var events []PowerEvent
	cancel := manager.OnSuspend(func() { events = append(events, PowerSuspend) })
	if !backend.setHandler || backend.handler == nil {
		t.Fatal("power handler was not installed")
	}
	backend.handler(PowerResume)
	backend.handler(PowerSuspend)
	if len(events) != 1 || events[0] != PowerSuspend {
		t.Fatalf("events = %v", events)
	}
	cancel()
	backend.handler(PowerSuspend)
	if len(events) != 1 {
		t.Fatalf("canceled listener received event: %v", events)
	}

	release, err := manager.KeepAwake("", true)
	if err != nil {
		t.Fatal(err)
	}
	if backend.keepAwake != 1 {
		t.Fatalf("keep awake count = %d", backend.keepAwake)
	}
	release()
	release()
	if backend.keepAwake != 0 {
		t.Fatalf("release was not idempotent: %d", backend.keepAwake)
	}
}
