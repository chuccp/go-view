package window

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"sync"
)

// Worker is an application-scoped unit with framework-managed lifecycle
// callbacks. Callbacks run on the UI thread. Embed WorkerBase for dependency
// lookup and worker lifecycle helpers.
type Worker interface {
	OnCreate(*ApplicationContext)
	OnStart(*Intent)
	OnDestroy()
}

// WorkerBase supplies no-op Worker callbacks and an embedded
// ApplicationContext for dependencies and lifecycle helpers.
type WorkerBase struct {
	*ApplicationContext
	manager *workerManager
	typ     reflect.Type
}

func (w *WorkerBase) bindWorkerRuntime(host *windowHost, manager *workerManager, typ reflect.Type) {
	if w == nil {
		return
	}
	w.ApplicationContext = host.applicationContext()
	w.manager = manager
	w.typ = typ
}

func (w *WorkerBase) bindWorkerApplicationContext(ctx *ApplicationContext) {
	if w != nil {
		w.ApplicationContext = ctx
	}
}

// OnCreate does nothing.
func (w *WorkerBase) OnCreate(*ApplicationContext) {}

// OnStart does nothing.
func (w *WorkerBase) OnStart(*Intent) {}

// OnDestroy does nothing.
func (w *WorkerBase) OnDestroy() {}

// Context returns the ApplicationContext for the current Worker run.
func (w *WorkerBase) Context() *ApplicationContext {
	if w == nil {
		return nil
	}
	return w.ApplicationContext
}

// StartWorker starts this or another configured Worker.
func (w *WorkerBase) StartWorker(worker Worker, intent *Intent) bool {
	if w == nil || w.manager == nil {
		return false
	}
	return w.manager.Start(worker, intent)
}

// StopSelf stops this Worker if it is still running.
func (w *WorkerBase) StopSelf() {
	if w != nil && w.manager != nil && w.typ != nil {
		w.manager.stopType(w.typ)
	}
}

// WorkerDefinition describes one configured Worker.
type WorkerDefinition struct {
	Factory       func() Worker
	StartOnLaunch bool
}

type workerInstance struct {
	worker          Worker
	typ             reflect.Type
	cancelLifecycle context.CancelFunc
}

type workerManager struct {
	mu          sync.Mutex
	host        *windowHost
	definitions map[reflect.Type]WorkerDefinition
	order       []reflect.Type
	prepared    map[reflect.Type]*workerInstance
	running     map[reflect.Type]*workerInstance
	initialized bool
}

func newWorkerManager(host *windowHost, definitions map[reflect.Type]WorkerDefinition, order []reflect.Type) *workerManager {
	copied := maps.Clone(definitions)
	if copied == nil {
		copied = make(map[reflect.Type]WorkerDefinition)
	}
	ordered := slices.Clone(order)
	if len(ordered) == 0 {
		for typ := range copied {
			ordered = append(ordered, typ)
		}
		slices.SortFunc(ordered, func(a, b reflect.Type) int { return cmp.Compare(a.String(), b.String()) })
	}
	return &workerManager{
		host:        host,
		definitions: copied,
		order:       ordered,
		prepared:    make(map[reflect.Type]*workerInstance),
		running:     make(map[reflect.Type]*workerInstance),
	}
}

func (m *workerManager) Initialize() error {
	if m == nil {
		return errors.New("goview: nil Worker manager")
	}
	m.mu.Lock()
	if m.initialized {
		m.mu.Unlock()
		return nil
	}
	order := append([]reflect.Type(nil), m.order...)
	m.mu.Unlock()
	for _, typ := range order {
		m.mu.Lock()
		definition := m.definitions[typ]
		m.mu.Unlock()
		if definition.Factory == nil {
			return fmt.Errorf("goview: Worker %s factory is nil", typ)
		}
		worker, err := callWorkerConstructor(typ, definition.Factory)
		if err != nil {
			return err
		}
		instance := &workerInstance{worker: worker, typ: typ}
		if binder, ok := worker.(interface {
			bindWorkerRuntime(*windowHost, *workerManager, reflect.Type)
		}); ok {
			binder.bindWorkerRuntime(m.host, m, typ)
		}
		if m.host.dependencies != nil {
			if err := m.host.dependencies.InjectInto(worker); err != nil {
				return fmt.Errorf("goview: inject Worker %s: %w", typ, err)
			}
			if err := m.host.dependencies.Inject(worker); err != nil {
				return err
			}
		}
		m.mu.Lock()
		m.prepared[typ] = instance
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.initialized = true
	m.mu.Unlock()
	return nil
}

func (m *workerManager) Start(worker Worker, intent *Intent) bool {
	if m == nil || m.host == nil || m.host.closing || isNilValue(worker) {
		return false
	}
	if m.host.root == nil {
		return false
	}
	if !m.host.root.isUIThread() {
		return false
	}
	typ := reflect.TypeOf(worker)
	key, definition, configured := m.definitionFor(typ)
	if !configured || definition.Factory == nil {
		return false
	}
	m.mu.Lock()
	instance := m.running[key]
	prepared := m.prepared[key]
	m.mu.Unlock()
	if instance != nil {
		return m.startExisting(instance, intent)
	}
	if prepared == nil {
		created, err := m.createInstance(key, definition)
		if err != nil {
			m.report(err)
			return false
		}
		prepared = created
	}
	m.mu.Lock()
	if current := m.running[key]; current != nil {
		m.mu.Unlock()
		return m.startExisting(current, intent)
	}
	m.running[key] = prepared
	m.mu.Unlock()

	lifecycleContext, cancelLifecycle := context.WithCancel(m.host.context())
	prepared.cancelLifecycle = cancelLifecycle
	workerContext := &ApplicationContext{
		host:    m.host,
		Context: lifecycleContext,
	}
	if binder, ok := prepared.worker.(interface {
		bindWorkerApplicationContext(*ApplicationContext)
	}); ok {
		binder.bindWorkerApplicationContext(workerContext)
	}
	if panicValue := safeCall(func() { prepared.worker.OnCreate(workerContext) }); panicValue != nil {
		m.report(fmt.Errorf("goview: Worker %s OnCreate panic: %v", key, panicValue))
		m.stopType(key)
		return false
	}
	m.mu.Lock()
	stillRunning := m.running[key] == prepared
	m.mu.Unlock()
	if !stillRunning {
		return true
	}
	return m.startExisting(prepared, intent)
}

func (m *workerManager) createInstance(typ reflect.Type, definition WorkerDefinition) (*workerInstance, error) {
	worker, err := callWorkerConstructor(typ, definition.Factory)
	if err != nil {
		return nil, err
	}
	instance := &workerInstance{worker: worker, typ: typ}
	if binder, ok := worker.(interface {
		bindWorkerRuntime(*windowHost, *workerManager, reflect.Type)
	}); ok {
		binder.bindWorkerRuntime(m.host, m, typ)
	}
	if m.host.dependencies != nil {
		if err := m.host.dependencies.InjectInto(worker); err != nil {
			return nil, fmt.Errorf("goview: inject Worker %s: %w", typ, err)
		}
		if err := m.host.dependencies.Inject(worker); err != nil {
			return nil, err
		}
	}
	m.mu.Lock()
	m.prepared[typ] = instance
	m.mu.Unlock()
	return instance, nil
}

func (m *workerManager) startExisting(instance *workerInstance, intent *Intent) bool {
	if instance == nil {
		return false
	}
	if panicValue := safeCall(func() { instance.worker.OnStart(intent) }); panicValue != nil {
		m.report(fmt.Errorf("goview: Worker %s OnStart panic: %v", instance.typ, panicValue))
		m.stopType(instance.typ)
		return false
	}
	m.mu.Lock()
	stillRunning := m.running[instance.typ] == instance
	m.mu.Unlock()
	return stillRunning
}

func (m *workerManager) Stop(worker Worker) bool {
	if m == nil || isNilValue(worker) {
		return false
	}
	typ := reflect.TypeOf(worker)
	key, _, ok := m.definitionFor(typ)
	if !ok {
		return false
	}
	return m.stopType(key)
}

func (m *workerManager) stopType(typ reflect.Type) bool {
	if m == nil || typ == nil {
		return false
	}
	if m.host != nil && m.host.root != nil && !m.host.root.isUIThread() {
		return false
	}
	key, _, ok := m.definitionFor(typ)
	if !ok {
		key = typ
	}
	m.mu.Lock()
	instance := m.running[key]
	delete(m.running, key)
	m.mu.Unlock()
	if instance == nil {
		return false
	}
	if instance.cancelLifecycle != nil {
		instance.cancelLifecycle()
		instance.cancelLifecycle = nil
	}
	if panicValue := safeCall(instance.worker.OnDestroy); panicValue != nil {
		m.report(fmt.Errorf("goview: Worker %s OnDestroy panic: %v", key, panicValue))
	}
	return true
}

func (m *workerManager) definitionFor(typ reflect.Type) (reflect.Type, WorkerDefinition, bool) {
	if m == nil || typ == nil {
		return nil, WorkerDefinition{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if definition, ok := m.definitions[typ]; ok {
		return typ, definition, true
	}
	for _, key := range m.order {
		definition, ok := m.definitions[key]
		if !ok {
			continue
		}
		if typ.AssignableTo(key) {
			return key, definition, true
		}
	}
	return nil, WorkerDefinition{}, false
}

func (m *workerManager) StartOnLaunch() {
	if m == nil {
		return
	}
	m.mu.Lock()
	order := append([]reflect.Type(nil), m.order...)
	m.mu.Unlock()
	for _, typ := range order {
		m.mu.Lock()
		definition := m.definitions[typ]
		prepared := m.prepared[typ]
		m.mu.Unlock()
		if !definition.StartOnLaunch || prepared == nil {
			continue
		}
		m.Start(prepared.worker, NewIntent(nil))
	}
}

func (m *workerManager) StopAll() {
	if m == nil {
		return
	}
	m.mu.Lock()
	order := append([]reflect.Type(nil), m.order...)
	m.mu.Unlock()
	for _, typ := range order {
		m.mu.Lock()
		_, running := m.running[typ]
		m.mu.Unlock()
		if running {
			m.stopType(typ)
		}
	}
}

func (m *workerManager) report(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
}

func callWorkerConstructor(typ reflect.Type, factory func() Worker) (worker Worker, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("goview: Worker %s factory panic: %v", typ, recovered)
		}
	}()
	worker = factory()
	if worker == nil {
		return nil, fmt.Errorf("goview: Worker factory returned nil for %s", typ)
	}
	return worker, nil
}
