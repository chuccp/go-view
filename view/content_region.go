package view

// ContentRegion is a retained region whose child view is produced from one
// State value. Application code stores state; the framework renders and
// replaces the region during the composition phase.
type ContentRegion[T any] struct {
	host    *FrameLayout
	state   *State[T]
	binding *StateBinding[T]
	render  func(T) ViewRef
}

// NewContentRegion binds a FrameLayout to a state-driven render function. The
// initial value is rendered immediately. Subsequent values are coalesced and
// committed by the ViewHost on the UI thread.
func NewContentRegion[T any](
	host *FrameLayout,
	initial T,
	render func(T) ViewRef,
	equal ...func(T, T) bool,
) *ContentRegion[T] {
	if host == nil || render == nil {
		return nil
	}
	region := &ContentRegion[T]{
		host:   host,
		state:  NewState(initial, equal...),
		render: render,
	}
	region.replace(initial)
	region.binding = region.state.Bind(host.View, StateReadComposition, func(value T) {
		region.replace(value)
	})
	_, version := region.state.Load()
	region.binding.markApplied(version)
	return region
}

// Set stores the next region value. It may be called from any goroutine.
func (r *ContentRegion[T]) Set(value T) bool {
	if r == nil || r.state == nil {
		return false
	}
	return r.state.Store(value)
}

// Load returns the current region value and version.
func (r *ContentRegion[T]) Load() (T, uint64) {
	if r == nil || r.state == nil {
		var zero T
		return zero, 0
	}
	return r.state.Load()
}

// Close detaches the state binding.
func (r *ContentRegion[T]) Close() {
	if r != nil && r.binding != nil {
		r.binding.Close()
	}
}

func (r *ContentRegion[T]) replace(value T) {
	if r == nil || r.host == nil || r.render == nil {
		return
	}
	next := r.render(value)
	if next == nil {
		r.host.ReplaceContent(nil)
		return
	}
	if r.host.GetChildCount() == 1 && r.host.GetChildAt(0) == next.BaseView() {
		return
	}
	r.host.ReplaceContent(next)
}
