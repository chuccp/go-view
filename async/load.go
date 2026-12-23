package async

import (
	"context"
)

// Progress describes one load progress update. Total may be zero when the
// operation does not know its final size and should show indeterminate
// progress instead.
type Progress struct {
	Current int64
	Total   int64
	Stage   string
	Detail  string
}

// Fraction returns a clamped value in the range 0..1. It returns zero when the
// operation has no known total.
func (p Progress) Fraction() float64 {
	if p.Total <= 0 || p.Current <= 0 {
		return 0
	}
	if p.Current >= p.Total {
		return 1
	}
	return float64(p.Current) / float64(p.Total)
}

// Percent returns Fraction as an integer in the range 0..100.
func (p Progress) Percent() int {
	return int(p.Fraction() * 100)
}

// ProgressReporter accepts progress updates from background work. Its Report
// method is safe to call from a worker goroutine. Consumers must only store
// thread-safe state.
type ProgressReporter interface {
	Report(Progress)
}

// LoadTask describes a cancellable load that reports progress. Callbacks run
// on the worker goroutine; View setters coalesce displayed state by frame.
type LoadTask[T any] struct {
	work     func(context.Context, ProgressReporter) (T, error)
	progress func(Progress)
	update   func(T, error)
}

// Load creates a progress-aware asynchronous load description.
//
//	handle := async.Load[Snapshot]().
//		Run(func(ctx context.Context, progress async.ProgressReporter) (Snapshot, error) {
//			progress.Report(async.Progress{Current: 1, Total: 4, Stage: "读取配置"})
//			return loadSnapshot(ctx)
//		}).
//		OnProgress(func(progress async.Progress) {
//			bar.SetValue(float32(progress.Fraction()))
//		}).
//		Then(func(snapshot Snapshot, err error) {
//			render(snapshot, err)
//		}).
//		Start(ctx)
func Load[T any]() *LoadTask[T] {
	return &LoadTask[T]{}
}

// Run sets the cancellable load work.
func (l *LoadTask[T]) Run(
	work func(context.Context, ProgressReporter) (T, error),
) *LoadTask[T] {
	if l != nil && work != nil {
		l.work = work
	}
	return l
}

// OnProgress sets the UI progress callback.
func (l *LoadTask[T]) OnProgress(update func(Progress)) *LoadTask[T] {
	if l != nil {
		l.progress = update
	}
	return l
}

// Then sets the UI completion callback.
func (l *LoadTask[T]) Then(update func(T, error)) *LoadTask[T] {
	if l != nil {
		l.update = update
	}
	return l
}

// Start runs the load on a worker goroutine. Cancellation drops progress and
// completion callbacks.
func (l *LoadTask[T]) Start(ctx context.Context) *TaskHandle {
	if l == nil || l.work == nil || ctx == nil {
		return nil
	}
	workCtx, cancel := context.WithCancel(ctx)
	handle := &TaskHandle{cancel: cancel}
	reporter := &loadProgressReporter{
		handle: handle,
		update: l.progress,
	}
	deliver := func(value T, err error) {
		if l.update == nil || handle.stopped() {
			return
		}
		l.update(value, err)
	}
	Go(func() error {
		value, err := l.work(workCtx, reporter)
		deliver(value, err)
		return nil
	}).Panic(func(err error) {
		var zero T
		deliver(zero, err)
	})
	return handle
}

type loadProgressReporter struct {
	handle *TaskHandle
	update func(Progress)
}

func (r *loadProgressReporter) Report(progress Progress) {
	if r == nil || r.update == nil || r.handle.stopped() {
		return
	}
	if !r.handle.stopped() {
		r.update(progress)
	}
}
