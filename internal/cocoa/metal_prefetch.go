//go:build darwin

package cocoa

import (
	"runtime"

	"github.com/chuccp/go-view/async"
	"github.com/ebitengine/purego/objc"
)

func newMetalDrawablePrefetcher(layer uintptr) *metalDrawablePrefetcher {
	prefetcher := &metalDrawablePrefetcher{layer: layer}
	prefetcher.start()
	return prefetcher
}

func (p *metalDrawablePrefetcher) start() {
	if p == nil || p.stop != nil || p.layer == 0 {
		return
	}
	p.requests = make(chan struct{}, 1)
	p.results = make(chan uintptr, 1)
	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	async.Go(func() error {
		p.run()
		return nil
	})
}

func (p *metalDrawablePrefetcher) run() {
	runtime.LockOSThread()
	defer close(p.done)
	for {
		select {
		case <-p.stop:
			return
		case <-p.requests:
		}
		var drawable uintptr
		withMetalPool(func() {
			drawable = metalNextDrawable(p.layer)
			if drawable != 0 {
				sendID(objc.ID(drawable), "retain")
			}
		})
		select {
		case p.results <- drawable:
		case <-p.stop:
			if drawable != 0 {
				sendID(objc.ID(drawable), "release")
			}
			return
		}
	}
}

func (p *metalDrawablePrefetcher) prefetch() {
	if p == nil || p.requests == nil {
		return
	}
	select {
	case p.requests <- struct{}{}:
	default:
	}
}

func (p *metalDrawablePrefetcher) take() uintptr {
	if p == nil || p.results == nil {
		return 0
	}
	select {
	case drawable := <-p.results:
		return drawable
	default:
	}
	p.prefetch()
	return <-p.results
}

func (p *metalDrawablePrefetcher) stopAndDrain() {
	if p == nil || p.stop == nil {
		return
	}
	close(p.stop)
	<-p.done
	p.stop = nil
	p.requests = nil
	p.done = nil
	for {
		select {
		case drawable := <-p.results:
			if drawable != 0 {
				sendID(objc.ID(drawable), "release")
			}
		default:
			p.results = nil
			return
		}
	}
}
