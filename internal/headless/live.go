package headless

import (
	"image"
	"sync"
	"time"
)

// LiveRequest is one event or capture queued by a live Headless handle.
type LiveRequest struct {
	Event *Event

	CaptureMaxDimension int
	OnImage             func(*image.RGBA, error)
}

// Live is a thread-safe request queue shared by the public Headless handle and
// the running backend. Run drains it from the UI goroutine.
type Live struct {
	mu     sync.Mutex
	queue  []LiveRequest
	closed bool
	wake   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// NewLive returns an empty live request queue.
func NewLive() *Live {
	return &Live{
		wake: make(chan struct{}, 1),
		done: make(chan struct{}),
	}
}

func (l *Live) signal() {
	if l == nil {
		return
	}
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// PostEvent appends an event, returning false once the run is closing.
func (l *Live) PostEvent(event Event) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return false
	}
	l.queue = append(l.queue, LiveRequest{Event: &event})
	l.mu.Unlock()
	l.signal()
	return true
}

// PostCapture appends a capture request, returning false once the run is
// closing.
func (l *Live) PostCapture(maxDimension int, onImage func(*image.RGBA, error)) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return false
	}
	l.queue = append(l.queue, LiveRequest{CaptureMaxDimension: maxDimension, OnImage: onImage})
	l.mu.Unlock()
	l.signal()
	return true
}

func (l *Live) take() ([]LiveRequest, bool) {
	if l == nil {
		return nil, true
	}
	l.mu.Lock()
	queue := l.queue
	l.queue = nil
	closed := l.closed
	l.mu.Unlock()
	return queue, closed
}

// Close stops accepting requests and wakes the run loop.
func (l *Live) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.signal()
}

// wait blocks until a request arrives, the run closes, or the timeout elapses.
func (l *Live) wait(timeout time.Duration) {
	if l == nil {
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-l.wake:
	case <-timer.C:
	}
}

// Abort reports err to queued captures and marks the run as exited. The UI
// calls it when setup fails before the backend loop starts.
func (l *Live) Abort(err error) {
	if l == nil {
		return
	}
	if err != nil {
		l.failPending(err)
	}
	l.Finish()
}

// Finish marks the run loop as exited and rejects further requests.
func (l *Live) Finish() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
	l.once.Do(func() { close(l.done) })
}

// Done closes when the run loop exits.
func (l *Live) Done() <-chan struct{} {
	if l == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return l.done
}

// failPending reports an error to captures that will not run.
func (l *Live) failPending(err error) {
	if l == nil {
		return
	}
	queue, _ := l.take()
	for _, request := range queue {
		if request.OnImage != nil {
			request.OnImage(nil, err)
		}
	}
}
