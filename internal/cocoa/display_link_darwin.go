//go:build darwin

package cocoa

import (
	"errors"
	"structs"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type displayLink struct {
	link           uintptr
	callback       uintptr
	callbackFn     any
	source         uintptr
	sourceCallback uintptr
	sourceFn       any
	context        cfRunLoopSourceContext
	runLoop        uintptr
	active         bool
	pending        atomic.Bool
}

type sharedDisplayDriverState struct {
	sync.Mutex
	link    *displayLink
	windows map[uintptr]struct{}
}

var sharedDisplayDriver = sharedDisplayDriverState{
	windows: make(map[uintptr]struct{}),
}

type cfRunLoopSourceContext struct {
	_               structs.HostLayout
	Version         int64
	Info            unsafe.Pointer
	Retain          uintptr
	Release         uintptr
	CopyDescription uintptr
	Equal           uintptr
	Hash            uintptr
	Schedule        uintptr
	Cancel          uintptr
	Perform         uintptr
}

var (
	coreVideoOnce sync.Once
	coreVideoErr  error

	cvCreate    func(*uintptr) int32
	cvSetOutput func(uintptr, uintptr, unsafe.Pointer) int32
	cvStart     func(uintptr) int32
	cvStop      func(uintptr) int32
	cvRelease   func(uintptr)

	cfSourceCreate        func(uintptr, int64, *cfRunLoopSourceContext) uintptr
	cfRunLoopGetMain      func() uintptr
	cfRunLoopAddSource    func(uintptr, uintptr, uintptr)
	cfRunLoopRemoveSource func(uintptr, uintptr, uintptr)
	cfRunLoopSourceSignal func(uintptr)
	cfRunLoopWakeUp       func(uintptr)
	cfRunLoopCommonModes  uintptr
)

func ensureCoreVideo() error {
	coreVideoOnce.Do(func() {
		lib, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreVideo.framework/CoreVideo",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			coreVideoErr = err
			return
		}
		purego.RegisterLibFunc(&cvCreate, lib, "CVDisplayLinkCreateWithActiveCGDisplays")
		purego.RegisterLibFunc(&cvSetOutput, lib, "CVDisplayLinkSetOutputCallback")
		purego.RegisterLibFunc(&cvStart, lib, "CVDisplayLinkStart")
		purego.RegisterLibFunc(&cvStop, lib, "CVDisplayLinkStop")
		purego.RegisterLibFunc(&cvRelease, lib, "CVDisplayLinkRelease")
		cfLib, err := purego.Dlopen(
			"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if err != nil {
			coreVideoErr = err
			return
		}
		purego.RegisterLibFunc(&cfSourceCreate, cfLib, "CFRunLoopSourceCreate")
		purego.RegisterLibFunc(&cfRunLoopGetMain, cfLib, "CFRunLoopGetMain")
		purego.RegisterLibFunc(&cfRunLoopAddSource, cfLib, "CFRunLoopAddSource")
		purego.RegisterLibFunc(&cfRunLoopRemoveSource, cfLib, "CFRunLoopRemoveSource")
		purego.RegisterLibFunc(&cfRunLoopSourceSignal, cfLib, "CFRunLoopSourceSignal")
		purego.RegisterLibFunc(&cfRunLoopWakeUp, cfLib, "CFRunLoopWakeUp")
		modeAddress, err := purego.Dlsym(cfLib, "kCFRunLoopCommonModes")
		if err != nil {
			coreVideoErr = err
			return
		}
		cfRunLoopCommonModes = **(**uintptr)(unsafe.Pointer(&modeAddress))
	})
	return coreVideoErr
}

func newDisplayLink() (*displayLink, error) {
	if err := ensureCoreVideo(); err != nil {
		return nil, err
	}
	link := &displayLink{}
	if cvCreate(&link.link) != 0 || link.link == 0 {
		return nil, errors.New("cocoa: cannot create display link")
	}
	link.callbackFn = func(
		_ uintptr,
		_ uintptr,
		_ uintptr,
		_ uint64,
		_ uintptr,
		_ uintptr,
	) int32 {
		if link.pending.CompareAndSwap(false, true) {
			link.requestMain()
		}
		return 0
	}
	link.callback = purego.NewCallback(link.callbackFn)
	if link.callback == 0 || cvSetOutput(link.link, link.callback, nil) != 0 {
		cvRelease(link.link)
		return nil, errors.New("cocoa: cannot configure display link")
	}
	link.runLoop = cfRunLoopGetMain()
	link.sourceFn = func(unsafe.Pointer) {
		runSharedDisplayFrame()
	}
	link.sourceCallback = purego.NewCallback(link.sourceFn)
	link.context = cfRunLoopSourceContext{Perform: link.sourceCallback}
	link.source = cfSourceCreate(0, 0, &link.context)
	if link.source != 0 && link.runLoop != 0 {
		cfRunLoopAddSource(link.runLoop, link.source, cfRunLoopCommonModes)
	}
	return link, nil
}

func (d *displayLink) requestMain() {
	if d == nil {
		return
	}
	if d.source != 0 && d.runLoop != 0 {
		cfRunLoopSourceSignal(d.source)
		cfRunLoopWakeUp(d.runLoop)
		return
	}
	for _, handle := range sharedDisplayDriver.handles() {
		if window := lookup(handle); window != nil && window.view != 0 {
			performOnMainThread(window.view, "goUIFrame:")
			return
		}
	}
}

func (d *displayLink) setActive(active bool) {
	if d == nil || d.link == 0 || d.active == active {
		return
	}
	if active {
		if cvStart(d.link) == 0 {
			d.active = true
		}
		return
	}
	cvStop(d.link)
	d.active = false
}

func (d *displayLink) release() {
	if d == nil || d.link == 0 {
		return
	}
	if d.active {
		cvStop(d.link)
	}
	if d.source != 0 && d.runLoop != 0 {
		cfRunLoopRemoveSource(d.runLoop, d.source, cfRunLoopCommonModes)
		cfRelease(d.source)
	}
	cvRelease(d.link)
	d.link = 0
	d.callback = 0
	d.callbackFn = nil
	d.source = 0
	d.sourceCallback = 0
	d.sourceFn = nil
}

func (d *sharedDisplayDriverState) handles() []uintptr {
	d.Lock()
	defer d.Unlock()
	handles := make([]uintptr, 0, len(d.windows))
	for handle := range d.windows {
		handles = append(handles, handle)
	}
	return handles
}

func (d *sharedDisplayDriverState) setActive(handle uintptr, active bool) {
	if d == nil || handle == 0 {
		return
	}
	d.Lock()
	defer d.Unlock()
	if active {
		d.windows[handle] = struct{}{}
	} else {
		delete(d.windows, handle)
	}
	if len(d.windows) == 0 {
		if d.link != nil {
			d.link.release()
			d.link = nil
		}
		return
	}
	if d.link == nil {
		link, err := newDisplayLink()
		if err != nil {
			return
		}
		d.link = link
	}
	d.link.setActive(true)
}
