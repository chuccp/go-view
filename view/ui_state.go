package view

import (
	"sync"
	"sync/atomic"
)

// StateReadKind declares which UI phase consumes a state value.
type StateReadKind uint8

const (
	StateReadDraw StateReadKind = iota + 1
	StateReadProperty
	StateReadLayout
	StateReadComposition
)

func (kind StateReadKind) refreshKind() RefreshKind {
	switch kind {
	case StateReadComposition:
		return RefreshComposition
	case StateReadLayout:
		return RefreshLayout
	case StateReadProperty:
		return RefreshProperty
	default:
		return RefreshDraw
	}
}

// State is a concurrent latest-value store with explicit UI readers.
type State[T any] struct {
	mu       sync.Mutex
	value    T
	version  uint64
	equal    func(T, T) bool
	bindings map[*StateBinding[T]]struct{}
}

// NewState creates a state value. equal, when provided, suppresses writes that
// do not change the visible value.
func NewState[T any](initial T, equal ...func(T, T) bool) *State[T] {
	state := &State[T]{value: initial, bindings: make(map[*StateBinding[T]]struct{})}
	if len(equal) > 0 {
		state.equal = equal[0]
	}
	return state
}

// Store replaces the latest value and returns false when equality suppresses
// the write.
func (s *State[T]) Store(value T) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	if s.equal != nil && s.equal(s.value, value) {
		s.mu.Unlock()
		return false
	}
	s.value = value
	s.version++
	bindings := make([]*StateBinding[T], 0, len(s.bindings))
	for binding := range s.bindings {
		bindings = append(bindings, binding)
	}
	s.mu.Unlock()
	for _, binding := range bindings {
		binding.notify()
	}
	return true
}

// Load returns the current value and version.
func (s *State[T]) Load() (T, uint64) {
	if s == nil {
		var zero T
		return zero, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value, s.version
}

// Bind declares that v consumes this state in one UI phase.
func (s *State[T]) Bind(
	v *View,
	kind StateReadKind,
	apply func(T),
) *StateBinding[T] {
	if s == nil || v == nil || apply == nil {
		return nil
	}
	binding := &StateBinding[T]{state: s, view: v, kind: kind, apply: apply}
	s.mu.Lock()
	if s.bindings == nil {
		s.bindings = make(map[*StateBinding[T]]struct{})
	}
	s.bindings[binding] = struct{}{}
	s.mu.Unlock()
	v.stateSlots = append(v.stateSlots, binding)
	if v.root != nil {
		binding.attach(v.root)
	}
	return binding
}

// StateBinding connects one State value to one View phase.
type StateBinding[T any] struct {
	mu         sync.Mutex
	state      *State[T]
	view       *View
	root       *viewRoot
	kind       StateReadKind
	apply      func(T)
	hasApplied bool
	applied    uint64
	queued     atomic.Bool
	closed     bool
}

// Close detaches this binding.
func (b *StateBinding[T]) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	state := b.state
	view := b.view
	b.state = nil
	b.view = nil
	b.root = nil
	b.mu.Unlock()
	if state != nil {
		state.mu.Lock()
		delete(state.bindings, b)
		state.mu.Unlock()
	}
	if view != nil {
		view.removeStateSlot(b)
	}
}

func (b *StateBinding[T]) notify() {
	if b == nil {
		return
	}
	b.mu.Lock()
	root := b.root
	if b.closed || root == nil || !b.queued.CompareAndSwap(false, true) {
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	root.enqueueState(b)
}

func (b *StateBinding[T]) attach(root *viewRoot) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.closed || b.state == nil {
		b.mu.Unlock()
		return
	}
	b.root = root
	_, version := b.state.Load()
	pending := !b.hasApplied || b.applied != version
	if pending {
		b.queued.Store(true)
	}
	b.mu.Unlock()
	if pending {
		root.enqueueState(b)
	}
}

func (b *StateBinding[T]) detach() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.root = nil
	b.queued.Store(false)
	b.mu.Unlock()
}

func (b *StateBinding[T]) commit() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.closed || b.state == nil || b.view == nil || b.root == nil {
		b.queued.Store(false)
		b.mu.Unlock()
		return
	}
	state := b.state
	view := b.view
	root := b.root
	apply := b.apply
	kind := b.kind
	b.queued.Store(false)
	b.mu.Unlock()

	value, version := state.Load()
	b.mu.Lock()
	if b.closed || b.hasApplied && b.applied == version {
		b.mu.Unlock()
		return
	}
	b.hasApplied = true
	b.applied = version
	b.mu.Unlock()
	sequence := root.invalidationSeq.Load()
	apply(value)
	if root.invalidationSeq.Load() == sequence {
		view.requestStateKind(kind)
	}
}

func (b *StateBinding[T]) markApplied(version uint64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if !b.closed {
		b.hasApplied = true
		b.applied = version
	}
	b.mu.Unlock()
}

func (v *View) requestStateKind(kind StateReadKind) {
	if v == nil {
		return
	}
	root := v.uiRoot.Load()
	if root == nil {
		v.pendingRefresh.Or(uint32(kind.refreshKind()))
		return
	}
	root.requestDirtyView(v, kind.refreshKind())
}
