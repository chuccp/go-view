package window

import (
	"reflect"
	"strings"
	"testing"
)

type registryLogger struct {
	Name string
}

type registryStore struct {
	Name string
}

type registryLoggerAPI interface {
	Label() string
}

func (l *registryLogger) Label() string { return l.Name }

type embeddedDependencies struct {
	Logger *registryLogger `inject:""`
}

type dependencyTarget struct {
	embeddedDependencies
	Store *registryStore `inject:""`
}

func TestDependencyRegistryStructInjection(t *testing.T) {
	registry := NewDependencyRegistry()
	logger := &registryLogger{Name: "logger"}
	store := &registryStore{Name: "store"}
	if err := registry.Inject(logger); err != nil {
		t.Fatal(err)
	}
	if err := registry.Inject(store); err != nil {
		t.Fatal(err)
	}
	target := &dependencyTarget{}
	if err := registry.InjectInto(target); err != nil {
		t.Fatal(err)
	}
	if target.Logger != logger || target.Store != store {
		t.Fatalf("injected logger=%p store=%p", target.Logger, target.Store)
	}
}

func TestDependencyRegistryRejectsMissingField(t *testing.T) {
	registry := NewDependencyRegistry()
	if err := registry.Inject(&registryLogger{Name: "logger"}); err != nil {
		t.Fatal(err)
	}
	err := registry.InjectInto(&dependencyTarget{})
	if err == nil || !strings.Contains(err.Error(), "dependency *window.registryStore required") {
		t.Fatalf("err = %v", err)
	}
}

func TestDependencyRegistryInterfaceLookup(t *testing.T) {
	registry := NewDependencyRegistry()
	logger := &registryLogger{Name: "interface"}
	if err := registry.Inject(logger); err != nil {
		t.Fatal(err)
	}
	resolved, ok := registry.Dependency[registryLoggerAPI]()
	if !ok || resolved.Label() != "interface" {
		t.Fatalf("interface lookup = %v, %v", resolved, ok)
	}
}

func TestDependencyRegistryOverwritesSameType(t *testing.T) {
	registry := NewDependencyRegistry()
	first := &registryLogger{Name: "first"}
	second := &registryLogger{Name: "second"}
	if err := registry.Inject(first); err != nil {
		t.Fatal(err)
	}
	if err := registry.Inject(second); err != nil {
		t.Fatal(err)
	}
	resolved, ok := registry.Dependency[*registryLogger]()
	if !ok || resolved != second {
		t.Fatalf("resolved = %p, %v; want %p", resolved, ok, second)
	}
}

func TestDependencyFactoryResolvedOnce(t *testing.T) {
	registry := NewDependencyRegistry()
	calls := 0
	if err := registry.InjectFactory(func(Application) *registryLogger {
		calls++
		return &registryLogger{Name: "factory"}
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Resolve(&ApplicationBase{}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Resolve(&ApplicationBase{}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("factory calls = %d, want 1", calls)
	}
}

func TestWorkerBaseTypedGetDependency(t *testing.T) {
	registry := NewDependencyRegistry()
	logger := &registryLogger{Name: "typed"}
	if err := registry.Inject(logger); err != nil {
		t.Fatal(err)
	}
	app := &ApplicationBase{}
	host := &windowHost{app: app, dependencies: registry}
	base := &WorkerBase{}
	base.bindWorkerRuntime(host, nil, reflect.TypeOf(logger))
	if base.App() != app || base.Context().App() != app {
		t.Fatalf("WorkerBase app=%p", base.App())
	}
	resolved, ok := base.GetDependency[*registryLogger]()
	if !ok || resolved != logger {
		t.Fatalf("GetDependency = %p, %v; want %p", resolved, ok, logger)
	}
	if got := base.MustGetDependency[*registryLogger](); got != logger {
		t.Fatalf("MustGetDependency = %p, want %p", got, logger)
	}
	if _, ok := base.GetDependency[*registryStore](); ok {
		t.Fatal("GetDependency found an unregistered dependency")
	}
}
