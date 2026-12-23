package window

import (
	"testing"

	"github.com/chuccp/go-view/device"
	publicsystem "github.com/chuccp/go-view/system"
)

func TestGetAdapterBuiltinsAreCached(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("main", nil))

	power, ok := root.ctx.GetAdapter[publicsystem.PowerAdapter]()
	if !ok {
		t.Fatal("publicsystem.PowerAdapter was not resolved")
	}
	powerAgain, ok := root.ctx.GetAdapter[publicsystem.PowerAdapter]()
	if !ok || powerAgain != power {
		t.Fatal("publicsystem.PowerAdapter was not cached")
	}

	wifi, ok := root.ctx.GetAdapter[device.WiFiAdapter]()
	if !ok {
		t.Fatal("device.WiFiAdapter was not resolved")
	}
	_ = wifi

	bluetooth, ok := root.ctx.GetAdapter[device.BluetoothAdapter]()
	if !ok {
		t.Fatal("device.BluetoothAdapter was not resolved")
	}
	_ = bluetooth

	camera, ok := root.ctx.GetAdapter[device.CameraAdapter]()
	if !ok {
		t.Fatal("device.CameraAdapter was not resolved")
	}
	_ = camera

	devices, ok := root.ctx.GetAdapter[*device.Manager]()
	if !ok || devices == nil {
		t.Fatal("device manager was not resolved")
	}

	if _, ok := root.ctx.GetAdapter[*missingAdapter](); ok {
		t.Fatal("missing adapter resolved unexpectedly")
	}
}

type customAdapter interface {
	Name() string
}

type customAdapterImpl struct {
	name string
}

func (s *customAdapterImpl) Name() string { return s.name }

func TestGetAdapterExplicitRegistry(t *testing.T) {
	registry := NewAdapterRegistry()
	calls := 0
	if err := registry.Register(func(*Context) customAdapter {
		calls++
		return &customAdapterImpl{name: "custom"}
	}); err != nil {
		t.Fatal(err)
	}
	host := newTestHost(&fakeBackend{})
	host.adapters = registry
	host.dependencies = NewDependencyRegistry()
	ctx := &Context{
		ApplicationContext: host.applicationContext(),
		core:               &windowCore{appHost: host},
	}

	first, ok := ctx.GetAdapter[customAdapter]()
	if !ok || first.Name() != "custom" {
		t.Fatalf("custom adapter = %v, %v", first, ok)
	}
	second, ok := ctx.GetAdapter[customAdapter]()
	if !ok || second != first {
		t.Fatal("custom adapter was not cached")
	}
	if calls != 1 {
		t.Fatalf("factory calls = %d, want 1", calls)
	}

	fallback := &customAdapterImpl{name: "fallback"}
	if err := host.dependencies.Inject(fallback); err != nil {
		t.Fatal(err)
	}
	host.adapters = nil
	ctx.adapters = nil
	if resolved, ok := ctx.GetAdapter[customAdapter](); ok {
		t.Fatalf("adapter resolved from dependencies: %v", resolved)
	}
}

func TestApplicationContextIsEmbeddedByWindowContext(t *testing.T) {
	host := newTestHost(&fakeBackend{})
	host.dependencies = NewDependencyRegistry()
	dependency := &customAdapterImpl{name: "application"}
	if err := host.dependencies.Inject(dependency); err != nil {
		t.Fatal(err)
	}
	application := host.applicationContext()
	ctx := &Context{
		ApplicationContext: application,
		core:               &windowCore{appHost: host},
	}
	if ctx.ApplicationContext != application || host.applicationContext() != application {
		t.Fatal("Window Context did not embed the supplied ApplicationContext")
	}
	resolved, ok := application.GetDependency[*customAdapterImpl]()
	if !ok || resolved != dependency {
		t.Fatalf("ApplicationContext.GetDependency = %#v, %v", resolved, ok)
	}
	resolved, ok = ctx.GetDependency[*customAdapterImpl]()
	if !ok || resolved != dependency {
		t.Fatalf("Context.GetDependency = %#v, %v", resolved, ok)
	}
	if _, ok := application.GetDependency[publicsystem.PowerAdapter](); ok {
		t.Fatal("ApplicationContext unexpectedly resolved a UI-backed built-in adapter")
	}
}

type missingAdapter interface {
	Missing()
}
