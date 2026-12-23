package view

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// ErrImageListIncomplete reports a batch slot that was not filled because a
// worker stopped before assigning it.
var ErrImageListIncomplete = errors.New("view: image list load incomplete")

// ErrImageListContextRequired reports a missing UI lifecycle context.
var ErrImageListContextRequired = errors.New("view: image list context is required")

// ImageListRequest describes one image in a batch. Width and height are
// physical pixels after applying window density.
type ImageListRequest struct {
	Source ImageSource
	Width  int
	Height int
}

// ImageListResult preserves the request index even when workers finish out of
// order.
type ImageListResult struct {
	Index int
	Image *Image
	Err   error
}

// ImageListProgress reports one completed batch slot.
type ImageListProgress struct {
	Completed int
	Total     int
	Index     int
	Err       error
}

// ImageListLoader loads image lists with bounded concurrency while reusing an
// ImageLoader cache. Results are always returned in request order.
type ImageListLoader struct {
	loader      *ImageLoader
	concurrency int
}

// NewImageListLoader creates a batch loader. A nil ImageLoader uses
// DefaultImageLoader; non-positive concurrency defaults to 4.
func NewImageListLoader(loader *ImageLoader, concurrency int) *ImageListLoader {
	if loader == nil {
		loader = DefaultImageLoader
	}
	if concurrency <= 0 {
		concurrency = 4
	}
	return &ImageListLoader{loader: loader, concurrency: concurrency}
}

// DefaultImageListLoader is the shared default batch loader.
var DefaultImageListLoader = NewImageListLoader(DefaultImageLoader, 4)

// Load starts a background batch and returns immediately. onProgress runs on a
// worker goroutine and must only store thread-safe state.
func (loader *ImageListLoader) Load(
	ctx context.Context,
	requests []ImageListRequest,
	onProgress func(ImageListProgress),
) *ImageListTask {
	if ctx == nil {
		task := &ImageListTask{
			done:    make(chan struct{}),
			results: make([]ImageListResult, len(requests)),
			filled:  make([]bool, len(requests)),
			total:   len(requests),
		}
		for index := range task.results {
			task.results[index] = ImageListResult{
				Index: index,
				Err:   ErrImageListContextRequired,
			}
		}
		task.doneOnce.Do(func() { close(task.done) })
		return task
	}
	taskCtx, cancel := context.WithCancel(ctx)
	task := &ImageListTask{
		ctx:      taskCtx,
		cancel:   cancel,
		done:     make(chan struct{}),
		results:  make([]ImageListResult, len(requests)),
		filled:   make([]bool, len(requests)),
		total:    len(requests),
		progress: onProgress,
	}
	if task.total == 0 {
		task.finish()
		return task
	}
	loader = normalizeImageListLoader(loader)
	workers := min(loader.concurrency, task.total)
	task.active.Store(int32(workers))
	var next atomic.Int64
	for range workers {
		if err := loader.loader.pool.Submit(task.ctx, func() {
			task.runWorker(loader.loader, requests, &next)
		}); err != nil {
			task.workerDone()
		}
	}
	return task
}

func normalizeImageListLoader(loader *ImageListLoader) *ImageListLoader {
	if loader == nil {
		return DefaultImageListLoader
	}
	copy := *loader
	if copy.loader == nil {
		copy.loader = DefaultImageLoader
	}
	if copy.concurrency <= 0 {
		copy.concurrency = 4
	}
	return &copy
}

// ImageListTask is one running image batch.
type ImageListTask struct {
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	doneOnce sync.Once
	active   atomic.Int32

	mu        sync.Mutex
	results   []ImageListResult
	filled    []bool
	completed int
	total     int
	progress  func(ImageListProgress)
}

// Done closes after all workers exit. Canceled or invalid slots are included
// in Results.
func (task *ImageListTask) Done() <-chan struct{} {
	if task == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return task.done
}

// Cancel signals workers to stop. Use Wait or Done to observe completion.
func (task *ImageListTask) Cancel() {
	if task != nil && task.cancel != nil {
		task.cancel()
	}
}

// Wait blocks until the batch exits and returns an ordered result snapshot.
func (task *ImageListTask) Wait() []ImageListResult {
	if task == nil {
		return nil
	}
	<-task.done
	task.mu.Lock()
	defer task.mu.Unlock()
	return append([]ImageListResult(nil), task.results...)
}

func (task *ImageListTask) store(index int, image *Image, err error) {
	if task == nil {
		return
	}
	task.mu.Lock()
	if task.filled[index] {
		task.mu.Unlock()
		return
	}
	task.filled[index] = true
	task.results[index] = ImageListResult{Index: index, Image: image, Err: err}
	task.completed++
	progress := task.progress
	event := ImageListProgress{
		Completed: task.completed,
		Total:     task.total,
		Index:     index,
		Err:       err,
	}
	task.mu.Unlock()
	if progress != nil {
		progress(event)
	}
}

func (task *ImageListTask) runWorker(
	loader *ImageLoader,
	requests []ImageListRequest,
	next *atomic.Int64,
) {
	defer task.workerDone()
	for {
		if task.ctx.Err() != nil {
			return
		}
		index := int(next.Add(1) - 1)
		if index >= task.total {
			return
		}
		request := requests[index]
		image, err := loader.loadSync(
			task.ctx,
			request.Source,
			request.Width,
			request.Height,
		)
		task.store(index, image, err)
	}
}

func (task *ImageListTask) workerDone() {
	if task == nil {
		return
	}
	if task.active.Add(-1) == 0 {
		task.finish()
	}
}

func (task *ImageListTask) finish() {
	task.doneOnce.Do(func() {
		task.mu.Lock()
		err := task.ctx.Err()
		if err == nil {
			err = ErrImageListIncomplete
		}
		for index := range task.results {
			if task.filled[index] {
				continue
			}
			task.results[index] = ImageListResult{Index: index, Err: err}
		}
		task.mu.Unlock()
		task.cancel()
		close(task.done)
	})
}
