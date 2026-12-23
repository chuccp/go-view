package async

import (
	"context"
	"sync"
)

// AsyncTask describes work that returns T and an optional state update. It
// holds no window and does not run by itself; Start runs it.
type AsyncTask[T any] struct {
	work    func() (T, error)
	workCtx func(context.Context) (T, error)
	update  func(T, error)
}

// Async creates an async task description. Go has no generic methods, so it
// is a package function:
//
//	task := async.Async[[]Item]().
//		Run(func() ([]Item, error) { return api.List() }).
//		Then(func(items []Item, err error) { w.render(items) })
//	handle := task.Start(ctx)
func Async[T any]() *AsyncTask[T] { return &AsyncTask[T]{} }

// Run sets the work. update, when provided, is the UI callback.
func (a *AsyncTask[T]) Run(work func() (T, error), update ...func(T, error)) *AsyncTask[T] {
	if work != nil {
		a.work = work
		a.workCtx = nil
	}
	if len(update) > 0 {
		a.update = update[0]
	}
	return a
}

// RunCtx is Run for work that observes cancellation through ctx.
func (a *AsyncTask[T]) RunCtx(work func(context.Context) (T, error), update ...func(T, error)) *AsyncTask[T] {
	if work != nil {
		a.work = nil
		a.workCtx = work
	}
	if len(update) > 0 {
		a.update = update[0]
	}
	return a
}

// Then sets the UI update and returns the task for chaining.
func (a *AsyncTask[T]) Then(update func(T, error)) *AsyncTask[T] {
	a.update = update
	return a
}

// Start runs the task in a goroutine. update runs on that goroutine and must
// only store thread-safe state, never mutate a View tree directly.
func (a *AsyncTask[T]) Start(ctx context.Context) *TaskHandle {
	if a == nil || ctx == nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	handle := &TaskHandle{cancel: cancel}
	if a.workCtx != nil {
		return startAsync(handle, func() (T, error) {
			return a.workCtx(runCtx)
		}, a.update)
	}
	if a.work == nil {
		cancel()
		return nil
	}
	return startAsync(handle, a.work, a.update)
}

// RunAsync starts task on ctx.
func RunAsync[T any](ctx context.Context, task *AsyncTask[T]) *TaskHandle {
	return task.Start(ctx)
}

// TaskHandle controls one running task.
type TaskHandle struct {
	mu        sync.Mutex
	cancelled bool
	cancel    context.CancelFunc
}

// Cancel cancels the work's context and drops the result: update will not run.
func (h *TaskHandle) Cancel() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.cancelled = true
	cancel := h.cancel
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (h *TaskHandle) stopped() bool {
	if h == nil {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cancelled
}

// LatestAsync runs only the newest task: Run cancels the previous one first.
// It is owned by the UI thread and is not safe for concurrent use.
type LatestAsync[T any] struct {
	handle *TaskHandle
}

// Run cancels the previous task, starts task, and keeps its handle.
func (l *LatestAsync[T]) Run(ctx context.Context, task *AsyncTask[T]) *TaskHandle {
	l.Cancel()
	l.handle = task.Start(ctx)
	return l.handle
}

// Cancel cancels the running task, if one exists.
func (l *LatestAsync[T]) Cancel() {
	if l == nil || l.handle == nil {
		return
	}
	l.handle.Cancel()
	l.handle = nil
}

// startAsync runs work on a goroutine. A panic becomes an *Error and the zero
// value. Cancel before completion prevents update from running.
func startAsync[T any](handle *TaskHandle, work func() (T, error), update func(T, error)) *TaskHandle {
	deliver := func(value T, err error) {
		if update == nil || handle.stopped() {
			return
		}
		update(value, err)
	}
	Go(func() error {
		value, err := work()
		deliver(value, err)
		return nil
	}).Panic(func(err error) {
		var zero T
		deliver(zero, err)
	})
	return handle
}
