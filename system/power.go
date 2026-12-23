package system

import (
	"strings"
	"sync"
	"time"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

// PowerEvent identifies a system power or session transition.
type PowerEvent = internalsystem.PowerEvent

const (
	PowerSuspend = internalsystem.PowerEventSuspend
	PowerResume  = internalsystem.PowerEventResume
	PowerLock    = internalsystem.PowerEventLock
	PowerUnlock  = internalsystem.PowerEventUnlock
)

// PowerAdapter is the system power and session adapter.
type PowerAdapter interface {
	Supported() bool
	KeepAwake(reason string, keepDisplayOn bool) (release func(), err error)
	IsOnBattery() bool
	IdleTime() time.Duration
	OnEvent(fn func(PowerEvent)) (cancel func())
	OnSuspend(fn func()) (cancel func())
	OnResume(fn func()) (cancel func())
	OnLock(fn func()) (cancel func())
	OnUnlock(fn func()) (cancel func())
}

// PowerBackend is the platform contract consumed by PowerManager.
type PowerBackend interface {
	Supported() bool
	KeepAwake(reason string, keepDisplayOn bool) (release func(), err error)
	IsOnBattery() bool
	IdleTime() time.Duration
	SetPowerEventHandler(handler func(PowerEvent)) bool
	IsUIThread() bool
}

// PowerManager exposes sleep inhibition, power state and session callbacks.
type PowerManager struct {
	backend PowerBackend

	mu         sync.Mutex
	listeners  []func(PowerEvent)
	handlerSet bool
}

// NewPowerManager creates a power manager backed by backend. A nil backend
// yields an unsupported manager.
func NewPowerManager(backend PowerBackend) *PowerManager {
	return &PowerManager{backend: backend}
}

// Supported reports whether the backend implements power management.
func (p *PowerManager) Supported() bool {
	return p != nil && p.backend != nil && p.backend.Supported()
}

// KeepAwake prevents system sleep until the returned release function is
// called. When keepDisplayOn is true, display sleep is inhibited as well.
func (p *PowerManager) KeepAwake(reason string, keepDisplayOn bool) (release func(), err error) {
	backend, err := p.requireBackend()
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "go-view background work"
	}
	rawRelease, err := backend.KeepAwake(reason, keepDisplayOn)
	if err != nil {
		return nil, err
	}
	if rawRelease == nil {
		rawRelease = func() {}
	}
	var once sync.Once
	return func() {
		once.Do(rawRelease)
	}, nil
}

// IsOnBattery reports whether the device is currently drawing battery power.
func (p *PowerManager) IsOnBattery() bool {
	backend := p.backendOrNil()
	return backend != nil && backend.IsOnBattery()
}

// IdleTime reports time since the last keyboard or pointer input.
func (p *PowerManager) IdleTime() time.Duration {
	backend := p.backendOrNil()
	if backend == nil {
		return 0
	}
	return backend.IdleTime()
}

// OnEvent registers a power/session callback. The callback runs on the UI
// thread. The returned function removes the listener.
func (p *PowerManager) OnEvent(fn func(PowerEvent)) (cancel func()) {
	if p == nil || fn == nil {
		return func() {}
	}
	p.installHandler()
	p.mu.Lock()
	p.listeners = append(p.listeners, fn)
	index := len(p.listeners) - 1
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if index >= 0 && index < len(p.listeners) {
			p.listeners[index] = nil
		}
	}
}

// OnSuspend registers a suspend callback.
func (p *PowerManager) OnSuspend(fn func()) (cancel func()) {
	return p.onSingleEvent(PowerSuspend, fn)
}

// OnResume registers a resume callback.
func (p *PowerManager) OnResume(fn func()) (cancel func()) {
	return p.onSingleEvent(PowerResume, fn)
}

// OnLock registers a screen-lock callback.
func (p *PowerManager) OnLock(fn func()) (cancel func()) {
	return p.onSingleEvent(PowerLock, fn)
}

// OnUnlock registers a screen-unlock callback.
func (p *PowerManager) OnUnlock(fn func()) (cancel func()) {
	return p.onSingleEvent(PowerUnlock, fn)
}

func (p *PowerManager) onSingleEvent(target PowerEvent, fn func()) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	return p.OnEvent(func(event PowerEvent) {
		if event == target {
			fn()
		}
	})
}

func (p *PowerManager) requireBackend() (PowerBackend, error) {
	if p == nil || p.backend == nil {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	if !p.backend.IsUIThread() {
		return nil, internalsystem.ErrAdapterUIThread
	}
	if !p.backend.Supported() {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	return p.backend, nil
}

func (p *PowerManager) backendOrNil() PowerBackend {
	if p == nil {
		return nil
	}
	return p.backend
}

func (p *PowerManager) installHandler() {
	p.mu.Lock()
	if p.handlerSet {
		p.mu.Unlock()
		return
	}
	p.handlerSet = true
	p.mu.Unlock()
	backend := p.backendOrNil()
	if backend == nil || !backend.SetPowerEventHandler(p.dispatch) {
		p.mu.Lock()
		p.handlerSet = false
		p.mu.Unlock()
	}
}

func (p *PowerManager) dispatch(event PowerEvent) {
	if p == nil {
		return
	}
	p.mu.Lock()
	listeners := append([]func(PowerEvent){}, p.listeners...)
	p.mu.Unlock()
	for _, listener := range listeners {
		if listener != nil {
			listener(event)
		}
	}
}
