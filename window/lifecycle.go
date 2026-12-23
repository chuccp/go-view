package window

import "sync"

// LifecycleState is the coarse lifecycle state of a Window.
type LifecycleState uint8

const (
	// StateInitialized means the instance exists but OnCreate has not finished.
	StateInitialized LifecycleState = iota
	// StateCreated means OnCreate finished and the window is hidden.
	StateCreated
	// StateShown means the window is visible but not active.
	StateShown
	// StateActive means the window is visible and active.
	StateActive
	// StateDestroyed is the terminal state.
	StateDestroyed
)

// String returns the state name.
func (s LifecycleState) String() string {
	switch s {
	case StateInitialized:
		return "initialized"
	case StateCreated:
		return "created"
	case StateShown:
		return "shown"
	case StateActive:
		return "active"
	case StateDestroyed:
		return "destroyed"
	default:
		return "unknown"
	}
}

// LifecycleEvent is delivered to LifecycleObserver after the corresponding
// Window callback.
type LifecycleEvent uint8

const (
	// EventCreate follows OnCreate.
	EventCreate LifecycleEvent = iota
	// EventShow follows OnShow.
	EventShow
	// EventActivate follows OnActivate.
	EventActivate
	// EventDeactivate follows OnDeactivate.
	EventDeactivate
	// EventHide follows OnHide.
	EventHide
	// EventDestroy follows OnDestroy.
	EventDestroy
)

// String returns the event name.
func (e LifecycleEvent) String() string {
	switch e {
	case EventCreate:
		return "create"
	case EventShow:
		return "show"
	case EventActivate:
		return "activate"
	case EventDeactivate:
		return "deactivate"
	case EventHide:
		return "hide"
	case EventDestroy:
		return "destroy"
	default:
		return "unknown"
	}
}

// LifecycleObserver receives lifecycle changes.
type LifecycleObserver interface {
	OnLifecycleEvent(event LifecycleEvent)
}

// LifecycleObserverFunc adapts a function to LifecycleObserver.
type LifecycleObserverFunc func(LifecycleEvent)

// OnLifecycleEvent calls f.
func (f LifecycleObserverFunc) OnLifecycleEvent(event LifecycleEvent) {
	if f != nil {
		f(event)
	}
}

type lifecycleEntry struct {
	id int
	o  LifecycleObserver
}

// Lifecycle exposes the state and observer API of one Window. The framework
// owns state transitions; observers run on the UI thread after the Window's
// own callback.
type Lifecycle struct {
	mu          sync.Mutex
	state       LifecycleState
	observers   []lifecycleEntry
	seq         int
	dispatching bool
	pendingAdd  []lifecycleEntry
}

func newLifecycle() *Lifecycle {
	return &Lifecycle{state: StateInitialized}
}

// State returns the current state.
func (l *Lifecycle) State() LifecycleState {
	if l == nil {
		return StateInitialized
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state
}

// AddObserver registers o and immediately replays the events that lead to the
// current state. It returns an idempotent removal function.
func (l *Lifecycle) AddObserver(o LifecycleObserver) (remove func()) {
	if l == nil || o == nil {
		return func() {}
	}
	l.mu.Lock()
	if l.state == StateDestroyed {
		l.mu.Unlock()
		o.OnLifecycleEvent(EventDestroy)
		return func() {}
	}
	l.seq++
	entry := lifecycleEntry{id: l.seq, o: o}
	if l.dispatching {
		l.pendingAdd = append(l.pendingAdd, entry)
		l.mu.Unlock()
		return l.removeFunc(entry.id)
	}
	l.observers = append(l.observers, entry)
	replay := replayEvents(l.state)
	l.mu.Unlock()

	for _, event := range replay {
		o.OnLifecycleEvent(event)
	}
	return l.removeFunc(entry.id)
}

func replayEvents(state LifecycleState) []LifecycleEvent {
	switch state {
	case StateCreated:
		return []LifecycleEvent{EventCreate}
	case StateShown:
		return []LifecycleEvent{EventCreate, EventShow}
	case StateActive:
		return []LifecycleEvent{EventCreate, EventShow, EventActivate}
	default:
		return nil
	}
}

func (l *Lifecycle) removeFunc(id int) func() {
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		for i, entry := range l.observers {
			if entry.id == id {
				l.observers = append(l.observers[:i], l.observers[i+1:]...)
				return
			}
		}
		for i, entry := range l.pendingAdd {
			if entry.id == id {
				l.pendingAdd = append(l.pendingAdd[:i], l.pendingAdd[i+1:]...)
				return
			}
		}
	}
}

// setState changes state before the Window callback for the transition.
func (l *Lifecycle) setState(state LifecycleState) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.state = state
	l.mu.Unlock()
}

// reset returns the lifecycle to Initialized after Recreate. The destroy event
// has already cleared observers.
func (l *Lifecycle) reset() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.state = StateInitialized
	l.observers = nil
	l.pendingAdd = nil
	l.dispatching = false
	l.mu.Unlock()
}

// dispatch delivers event to the current observers in registration order.
func (l *Lifecycle) dispatch(event LifecycleEvent) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.dispatching = true
	observers := make([]LifecycleObserver, len(l.observers))
	for i, entry := range l.observers {
		observers[i] = entry.o
	}
	l.mu.Unlock()

	for _, o := range observers {
		o.OnLifecycleEvent(event)
	}

	l.mu.Lock()
	l.dispatching = false
	pending := l.pendingAdd
	l.pendingAdd = nil
	l.observers = append(l.observers, pending...)
	if event == EventDestroy {
		l.observers = nil
	}
	l.mu.Unlock()

	// An observer added during the dispatch is synchronized after the current
	// event; it does not participate in it. Only do this while the window is
	// still alive.
	if event != EventDestroy {
		state := l.State()
		for _, entry := range pending {
			for _, ev := range replayEvents(state) {
				entry.o.OnLifecycleEvent(ev)
			}
		}
	}
}
