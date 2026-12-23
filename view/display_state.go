package view

// DisplayState is the draw-bound convenience adapter over State.
type DisplayState[T any] struct {
	state   *State[T]
	binding *StateBinding[T]
}

// NewDisplayState binds a draw reader to v.
func NewDisplayState[T any](v *View, apply func(T)) *DisplayState[T] {
	return NewDisplayStateEqual(v, nil, apply)
}

// NewDisplayStateEqual is NewDisplayState with visible-value equality.
func NewDisplayStateEqual[T any](
	v *View,
	equal func(T, T) bool,
	apply func(T),
) *DisplayState[T] {
	if v == nil || apply == nil {
		return nil
	}
	var zero T
	state := NewState(zero, equal)
	binding := state.Bind(v, StateReadDraw, apply)
	// DisplayState is an edge-triggered adapter: it starts publishing after
	// Store, not from State's initial value. Mark that initial value consumed so
	// attaching to an already-painted View does not emit a spurious zero value.
	_, initialVersion := state.Load()
	binding.markApplied(initialVersion)
	return &DisplayState[T]{state: state, binding: binding}
}

// Store replaces the pending value.
func (s *DisplayState[T]) Store(value T) {
	if s != nil && s.state != nil {
		s.state.Store(value)
	}
}

// Load returns the latest value and version.
func (s *DisplayState[T]) Load() (T, uint64) {
	if s == nil || s.state == nil {
		var zero T
		return zero, 0
	}
	return s.state.Load()
}

// Close permanently detaches the state reader.
func (s *DisplayState[T]) Close() {
	if s != nil && s.binding != nil {
		s.binding.Close()
	}
}

type stateCommitter interface {
	attach(*viewRoot)
	detach()
	commit()
}

var _ stateCommitter = (*StateBinding[int])(nil)

func (r *viewRoot) enqueueState(state stateCommitter) {
	if r == nil || state == nil {
		return
	}
	r.stateMu.Lock()
	if r.stateQueued == nil {
		r.stateQueued = make(map[stateCommitter]struct{})
	}
	if _, exists := r.stateQueued[state]; exists {
		r.stateMu.Unlock()
		return
	}
	r.stateQueued[state] = struct{}{}
	r.pendingState = append(r.pendingState, state)
	r.stateMu.Unlock()
	r.queue.Invalidate()
}

func (r *viewRoot) detachState(state stateCommitter) {
	if r == nil || state == nil {
		return
	}
	r.stateMu.Lock()
	delete(r.stateQueued, state)
	r.stateMu.Unlock()
}

func (r *viewRoot) processStates() {
	if r == nil {
		return
	}
	r.stateMu.Lock()
	pending := r.pendingState
	r.pendingState = nil
	clear(r.stateQueued)
	r.stateMu.Unlock()
	for _, state := range pending {
		state.commit()
	}
}

func (r *viewRoot) hasPendingStates() bool {
	if r == nil {
		return false
	}
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	return len(r.pendingState) > 0
}

func (v *View) removeStateSlot(target stateCommitter) {
	if v == nil || target == nil {
		return
	}
	for i, state := range v.stateSlots {
		if state == target {
			v.stateSlots = append(v.stateSlots[:i], v.stateSlots[i+1:]...)
			return
		}
	}
}
