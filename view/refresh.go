package view

import "sync"

// RefreshKind classifies work for the next display frame.
type RefreshKind uint8

const (
	// RefreshDraw re-records a view's local draw commands.
	RefreshDraw RefreshKind = 1 << iota
	// RefreshLayout requests measure and layout.
	RefreshLayout
	// RefreshProperty updates node placement/rendering properties without
	// re-recording local draw commands.
	RefreshProperty
	// RefreshComposition rebuilds a view subtree composition.
	RefreshComposition
)

// RefreshQueue is the UI refresh notification queue. RequestLayout and
// Invalidate enqueue notifications here; the UI loop drains them, coalesces
// repeated requests, runs one layout pass and then paints at most one frame.
//
// It is safe for the window backend to wake the loop from another goroutine;
// the queue itself only stores flags and calls wake once when it transitions
// from empty to non-empty.
type RefreshQueue struct {
	mu      sync.Mutex
	pending RefreshKind
	wake    func()
}

// NewRefreshQueue creates an empty queue. wake, if non-nil, is called when the
// queue goes from empty to non-empty.
func NewRefreshQueue(wake func()) *RefreshQueue {
	return &RefreshQueue{wake: wake}
}

// SetWake replaces the wake callback.
func (q *RefreshQueue) SetWake(wake func()) {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.wake = wake
	q.mu.Unlock()
}

// Notify enqueues a refresh notification and applies dependency implications.
func (q *RefreshQueue) Notify(kind RefreshKind) {
	if q == nil || kind == 0 {
		return
	}
	if kind&RefreshComposition != 0 {
		kind |= RefreshLayout
	}
	q.mu.Lock()
	wasEmpty := q.pending == 0
	q.pending |= kind
	wake := q.wake
	q.mu.Unlock()
	if wasEmpty && wake != nil {
		wake()
	}
}

// RequestLayout enqueues a layout notification.
func (q *RefreshQueue) RequestLayout() { q.Notify(RefreshLayout) }

// Invalidate enqueues a draw notification.
func (q *RefreshQueue) Invalidate() { q.Notify(RefreshDraw) }

// RequestComposition enqueues a scene composition rebuild.
func (q *RefreshQueue) RequestComposition() { q.Notify(RefreshComposition) }

// RequestProperty enqueues a property-only update.
func (q *RefreshQueue) RequestProperty() { q.Notify(RefreshProperty) }

// Pending reports the notifications waiting to be processed.
func (q *RefreshQueue) Pending() RefreshKind {
	if q == nil {
		return 0
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pending
}

// Take removes and returns all pending notifications. The caller is expected
// to run a layout pass first when RefreshLayout is set, then paint when either
// flag is set.
func (q *RefreshQueue) Take() RefreshKind {
	if q == nil {
		return 0
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	kind := q.pending
	q.pending = 0
	return kind
}
