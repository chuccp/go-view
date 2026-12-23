package async

import (
	"errors"
	"fmt"
	"sync"
)

type goroutineErrorKind uint8

const (
	goroutineNoError goroutineErrorKind = iota
	goroutineReturnedError
	goroutinePanic
)

// Goroutine is the handle returned by Go. Error and Panic register the two
// asynchronous outcomes; Wait waits for completion.
type Goroutine struct {
	done chan struct{}

	mu        sync.Mutex
	err       error
	kind      goroutineErrorKind
	finished  bool
	delivered bool
	onError   func(error)
	onPanic   func(error)
}

// Go starts a goroutine running fn.
//
// The error returned by fn is a normal application error and is delivered to
// the handler registered with Error. A panic is recovered together with its
// stack and delivered to Panic. Neither handler runs on success.
//
//	async.Go(func() error {
//		return doWork()
//	}).Error(func(err error) {
//		log.Println("work failed:", err)
//	}).Panic(func(err error) {
//		var panicErr *async.Error
//		if errors.As(err, &panicErr) {
//			log.Printf("panic: %v\n%s", panicErr.Err, panicErr.StackTrace())
//		}
//	})
//
// Handlers run on the background goroutine (or immediately inside the
// registration method if the goroutine already finished). A nil fn is
// reported through Error.
func Go(fn func() error) *Goroutine {
	g := &Goroutine{done: make(chan struct{})}
	if fn == nil {
		g.finish(goroutineReturnedError, errors.New("async: nil function"))
		return g
	}
	go g.run(fn)
	return g
}

func (g *Goroutine) run(fn func() error) {
	var err error
	defer func() {
		if r := recover(); r != nil {
			g.finish(goroutinePanic, NewError(fmt.Errorf("async: panic: %v", r)))
			return
		}
		if err != nil {
			g.finish(goroutineReturnedError, err)
			return
		}
		g.finish(goroutineNoError, nil)
	}()
	err = fn()
}

// Error registers the handler for an error returned by fn. It may be called
// before or after the goroutine finishes; a late registration still receives
// an error that has not been delivered yet. A nil handler is ignored.
//
// Error returns g for chaining.
func (g *Goroutine) Error(handler func(error)) *Goroutine {
	return g.setHandler(goroutineReturnedError, handler)
}

// Panic registers the handler for a recovered panic. The error is an
// *async.Error carrying the captured stack. Late registration follows the same
// rules as Error.
func (g *Goroutine) Panic(handler func(error)) *Goroutine {
	return g.setHandler(goroutinePanic, handler)
}

// Wait blocks until fn exits and returns its returned error or panic. It does
// not consume the error: a registered handler is still called.
func (g *Goroutine) Wait() error {
	if g == nil {
		return nil
	}
	if g.done != nil {
		<-g.done
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.err
}

func (g *Goroutine) setHandler(kind goroutineErrorKind, handler func(error)) *Goroutine {
	if g == nil || handler == nil {
		return g
	}
	var report error
	g.mu.Lock()
	if kind == goroutinePanic {
		g.onPanic = handler
	} else {
		g.onError = handler
	}
	if !g.delivered && g.finished && g.kind == kind && g.err != nil {
		g.delivered = true
		report = g.err
	}
	g.mu.Unlock()
	if report != nil {
		handler(report)
	}
	return g
}

func (g *Goroutine) finish(kind goroutineErrorKind, err error) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.err = err
	g.kind = kind
	g.finished = true
	var handler func(error)
	if err != nil && !g.delivered {
		switch kind {
		case goroutineReturnedError:
			handler = g.onError
		case goroutinePanic:
			handler = g.onPanic
		}
		if handler != nil {
			g.delivered = true
		}
	}
	close(g.done)
	g.mu.Unlock()
	if handler != nil {
		handler(err)
	}
}
