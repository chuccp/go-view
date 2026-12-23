package window

import (
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/chuccp/go-view/device"
	publicsystem "github.com/chuccp/go-view/system"
)

// AdapterRegistry stores explicit adapter factories keyed by type.
type AdapterRegistry struct {
	mu        sync.Mutex
	factories map[reflect.Type]func(*Context) any
}

// NewAdapterRegistry creates an empty adapter registry.
func NewAdapterRegistry() *AdapterRegistry {
	return &AdapterRegistry{factories: make(map[reflect.Type]func(*Context) any)}
}

// Register installs or replaces a factory for T. The factory is evaluated
// lazily once per Window that requests T.
func (r *AdapterRegistry) Register[T any](factory func(*Context) T) error {
	if r == nil {
		return errors.New("goview: nil AdapterRegistry")
	}
	if factory == nil {
		return fmt.Errorf("goview: adapter %s factory is nil", reflect.TypeFor[T]())
	}
	r.mu.Lock()
	r.factories[reflect.TypeFor[T]()] = func(c *Context) any {
		return factory(c)
	}
	r.mu.Unlock()
	return nil
}

func (r *AdapterRegistry) resolve(c *Context, typ reflect.Type) (any, bool) {
	if r == nil || typ == nil {
		return nil, false
	}
	r.mu.Lock()
	factory := r.factories[typ]
	r.mu.Unlock()
	if factory == nil {
		return nil, false
	}
	defer func() {
		if recovered := recover(); recovered != nil && c != nil && c.core != nil && c.core.appHost != nil {
			c.core.appHost.reportPanic(recovered)
		}
	}()
	adapter := factory(c)
	return adapter, !isNilValue(adapter)
}

type adapterCandidate struct {
	typ    reflect.Type
	create func(*Context) any
}

func builtinAdapterCandidates() []adapterCandidate {
	return []adapterCandidate{
		{reflect.TypeFor[*publicsystem.PowerManager](), func(c *Context) any {
			return c.core.appHost.powerManager()
		}},
		{reflect.TypeFor[*publicsystem.NotificationManager](), func(c *Context) any {
			return c.core.appHost.notificationManager()
		}},
		{reflect.TypeFor[*publicsystem.ShellManager](), func(c *Context) any {
			return c.core.appHost.shellManager()
		}},
		{reflect.TypeFor[*publicsystem.ScreenManager](), func(c *Context) any {
			return c.core.appHost.screenManager()
		}},
		{reflect.TypeFor[*publicsystem.GlobalShortcutManager](), func(c *Context) any {
			return c.core.appHost.globalShortcutManager()
		}},
		{reflect.TypeFor[*publicsystem.ClipboardManager](), func(c *Context) any {
			return c.core.appHost.clipboardManager()
		}},
		{reflect.TypeFor[device.WiFiAdapter](), func(c *Context) any {
			return device.NewWiFiAdapter(c.core.appHost.deviceManager())
		}},
		{reflect.TypeFor[device.BluetoothAdapter](), func(c *Context) any {
			return device.NewBluetoothAdapter(c.core.appHost.deviceManager())
		}},
		{reflect.TypeFor[device.CameraAdapter](), func(c *Context) any {
			return device.NewCameraAdapter(c.core.appHost.deviceManager())
		}},
		{reflect.TypeFor[device.MicrophoneAdapter](), func(c *Context) any {
			return device.NewMicrophoneAdapter(c.core.appHost.deviceManager())
		}},
		{reflect.TypeFor[device.AudioOutputAdapter](), func(c *Context) any {
			return device.NewAudioOutputAdapter(c.core.appHost.deviceManager())
		}},
		{reflect.TypeFor[*device.Manager](), func(c *Context) any {
			return c.core.appHost.deviceManager()
		}},
	}
}

// GetAdapter resolves a platform adapter by type. Explicit adapter
// registrations take precedence over built-in adapters; application
// dependencies are never consulted.
func (c *Context) GetAdapter[T any]() (T, bool) {
	var zero T
	if c == nil || c.core == nil || c.core.appHost == nil {
		return zero, false
	}
	typ := reflect.TypeFor[T]()
	if adapter, ok := c.adapters[typ]; ok {
		value, ok := adapter.(T)
		return value, ok
	}
	if c.adapters == nil {
		c.adapters = make(map[reflect.Type]any)
	}
	var adapter any
	var ok bool
	if registry := c.core.appHost.adapters; registry != nil {
		adapter, ok = registry.resolve(c, typ)
	}
	if !ok {
		for _, candidate := range builtinAdapterCandidates() {
			if !candidate.typ.AssignableTo(typ) {
				continue
			}
			adapter = candidate.create(c)
			ok = adapter != nil
			break
		}
	}
	if !ok {
		return zero, false
	}
	if isNilValue(adapter) {
		return zero, false
	}
	value, ok := adapter.(T)
	if !ok {
		return zero, false
	}
	c.adapters[typ] = value
	return value, true
}

// MustGetAdapter resolves an adapter or panics when no implementation is
// registered for T.
func (c *Context) MustGetAdapter[T any]() T {
	adapter, ok := c.GetAdapter[T]()
	if !ok {
		panic(fmt.Sprintf("goview: adapter %s is unavailable", reflect.TypeFor[T]()))
	}
	return adapter
}
