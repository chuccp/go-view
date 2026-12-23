package async

import (
	"context"
	"errors"
	"runtime"
	"sync"
)

// ErrPoolClosed is returned when submitting to a closed Pool.
var ErrPoolClosed = errors.New("async: pool closed")

// ErrPoolContextRequired reports a missing lifecycle context.
var ErrPoolContextRequired = errors.New("async: pool context is required")

type poolJob struct {
	ctx context.Context
	run func()
}

// Pool runs jobs with a fixed maximum number of reusable workers. Workers are
// started lazily through async.Go and never exceed MaxWorkers.
type Pool struct {
	jobs       chan poolJob
	stop       chan struct{}
	maxWorkers int

	mu        sync.Mutex
	workers   int
	idle      int
	closed    bool
	closeOnce sync.Once
	onPanic   func(any)
	completed uint64
}

// NewPool creates a bounded pool. Defaults are GOMAXPROCS workers and a queue
// of 256 jobs.
func NewPool(maxWorkers, maxQueue int) *Pool {
	if maxWorkers <= 0 {
		maxWorkers = max(runtime.GOMAXPROCS(0), 1)
	}
	if maxQueue <= 0 {
		maxQueue = 256
	}
	return &Pool{
		jobs:       make(chan poolJob, maxQueue),
		stop:       make(chan struct{}),
		maxWorkers: maxWorkers,
	}
}

// MaxWorkers returns the hard worker limit.
func (p *Pool) MaxWorkers() int {
	if p == nil {
		return 0
	}
	return p.maxWorkers
}

// Submit queues one job. It applies backpressure when the queue is full and
// returns when the job is accepted or ctx is canceled.
func (p *Pool) Submit(ctx context.Context, run func()) error {
	if p == nil || run == nil {
		return errors.New("async: invalid pool job")
	}
	if ctx == nil {
		return ErrPoolContextRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return ErrPoolClosed
	}
	p.ensureWorker()
	job := poolJob{ctx: ctx, run: run}
	select {
	case p.jobs <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-p.stop:
		return ErrPoolClosed
	}
}

// Close stops accepting jobs and cancels idle workers. Jobs already running
// finish normally; queued jobs may be abandoned.
func (p *Pool) Close() {
	if p == nil {
		return
	}
	p.closeOnce.Do(func() {
		p.mu.Lock()
		p.closed = true
		p.mu.Unlock()
		close(p.stop)
	})
}

// Stats returns the worker count, queued job count and completed job count.
func (p *Pool) Stats() (workers, queued int, completed uint64) {
	if p == nil {
		return 0, 0, 0
	}
	p.mu.Lock()
	workers = p.workers
	completed = p.completed
	p.mu.Unlock()
	return workers, len(p.jobs), completed
}

// SetPanicHandler reports a recovered job panic without stopping the worker.
func (p *Pool) SetPanicHandler(handler func(any)) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.onPanic = handler
	p.mu.Unlock()
}

func (p *Pool) ensureWorker() {
	p.mu.Lock()
	if p.closed || p.workers >= p.maxWorkers {
		p.mu.Unlock()
		return
	}
	if p.idle >= len(p.jobs)+1 {
		p.mu.Unlock()
		return
	}
	p.workers++
	p.idle++
	p.mu.Unlock()
	Go(func() error {
		p.worker()
		return nil
	})
}

func (p *Pool) worker() {
	defer func() {
		p.mu.Lock()
		p.workers--
		p.idle--
		p.mu.Unlock()
	}()
	for {
		select {
		case <-p.stop:
			return
		case job := <-p.jobs:
			p.mu.Lock()
			p.idle--
			p.mu.Unlock()
			p.run(job.run)
			p.mu.Lock()
			p.idle++
			p.mu.Unlock()
		}
	}
}

func (p *Pool) run(run func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			p.mu.Lock()
			handler := p.onPanic
			p.mu.Unlock()
			if handler != nil {
				handler(recovered)
			}
		}
		p.mu.Lock()
		p.completed++
		p.mu.Unlock()
	}()
	run()
}
