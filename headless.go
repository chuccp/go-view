package goview

import (
	"errors"
	"image"
	"sync"
	"time"

	"github.com/chuccp/go-view/internal/headless"
	"github.com/chuccp/go-view/view"
	"github.com/chuccp/go-view/window"
)

type ScreenshotOptions struct {
	// Density renders the virtual window at this scale. Zero selects 1.
	// For example Density 2 turns a 720x420 DIP window into a 1440x840 pixel
	// image before MaxDimension scaling.
	Density float32
	// MaxDimension limits the longest edge of the returned image; zero uses
	// 1200 pixels.
	MaxDimension int
	Image        *image.RGBA
}

// Headless drives a headless run, either as a declarative script or as a live
// handle. Build one with NewHeadless, chain event and capture methods in call
// order, then pass it to UI.Headless.
//
// By default a run drains the queued methods once and returns. Call Live to
// keep the run active: start UI.Run in one goroutine, call event methods and
// Screenshot from another, then Close the handle. MouseDown and MouseUp
// default to the left button when no button is supplied.
type Headless struct {
	mu             sync.Mutex
	settle         time.Duration
	density        float32
	fallbackFonts  []string
	live           *headless.Live
	liveMode       bool
	captureDensity float32
}

// NewHeadless returns a headless handle configured by construction options.
func NewHeadless(options ...Option) *Headless {
	config := window.ConfigureHeadless(options...)
	h := &Headless{
		live:          headless.NewLive(),
		settle:        config.Settle,
		density:       config.Density,
		fallbackFonts: append([]string(nil), config.FallbackFonts...),
		liveMode:      config.Live,
	}
	return h
}

func (h *Headless) queue() *headless.Live {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.live == nil {
		h.live = headless.NewLive()
	}
	return h.live
}

func (h *Headless) enqueue(event headless.Event) *Headless {
	if h != nil {
		h.queue().PostEvent(event)
	}
	return h
}

func (h *Headless) mouseButton(buttons []view.MouseButton) view.MouseButton {
	if len(buttons) > 0 {
		return buttons[0]
	}
	return view.MouseLeft
}

// Capture queues a capture that settles first, then stores the current frame
// in options.Image. MaxDimension is per capture; Density is fixed for the whole
// run. In live mode use Screenshot instead when the caller must wait.
func (h *Headless) Capture(options *ScreenshotOptions) *Headless {
	if h == nil || options == nil {
		return h
	}
	h.mu.Lock()
	if h.captureDensity <= 0 && options.Density > 0 {
		h.captureDensity = options.Density
	}
	h.mu.Unlock()
	target := options
	h.queue().PostCapture(options.MaxDimension, func(frame *image.RGBA, err error) {
		if err == nil {
			target.Image = frame
		}
	})
	return h
}

// Screenshot settles, captures the current frame into options.Image, and
// blocks until the UI goroutine has completed it. It requires Live mode and
// must be called from a different goroutine than Run.
func (h *Headless) Screenshot(options *ScreenshotOptions) error {
	if h == nil {
		return errors.New("goview: nil Headless handle")
	}
	if options == nil {
		return errors.New("goview: nil ScreenshotOptions")
	}
	h.mu.Lock()
	liveMode := h.liveMode
	h.mu.Unlock()
	if !liveMode {
		return errors.New("goview: Headless.Screenshot requires Live mode")
	}
	result := make(chan error, 1)
	if !h.queue().PostCapture(options.MaxDimension, func(frame *image.RGBA, err error) {
		if err == nil {
			options.Image = frame
		}
		result <- err
	}) {
		return errors.New("goview: headless run is closed")
	}
	return <-result
}

// Close stops a live run and wakes Run so it can return. It is safe to call
// more than once. Script-mode runs finish without calling Close.
func (h *Headless) Close() {
	if h != nil {
		h.queue().Close()
	}
}

// Done closes after the live request loop exits. Use it to wait for Run to
// finish cleaning up.
func (h *Headless) Done() <-chan struct{} {
	if h == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return h.queue().Done()
}

func (h *Headless) finish(err error) {
	if h == nil {
		return
	}
	live := h.queue()
	if err != nil {
		live.Abort(err)
		return
	}
	live.Finish()
}

func (h *Headless) backendConfig() headless.Config {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.live == nil {
		h.live = headless.NewLive()
	}
	return headless.Config{
		Settle:        h.settle,
		Density:       h.density,
		FallbackFonts: append([]string(nil), h.fallbackFonts...),
		Live:          h.live,
		LiveMode:      h.liveMode,
	}
}

func (h *Headless) captureScale() float32 {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.captureDensity
}

// MouseMove moves the pointer to window DIP coordinates.
func (h *Headless) MouseMove(x, y float32) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventMouseMove, X: x, Y: y})
}

// MouseLeave sends a pointer leave.
func (h *Headless) MouseLeave() *Headless {
	return h.enqueue(headless.Event{Type: headless.EventMouseLeave})
}

// MouseDown presses a pointer button at window DIP coordinates.
func (h *Headless) MouseDown(x, y float32, button ...view.MouseButton) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventMouseDown, X: x, Y: y, Button: h.mouseButton(button)})
}

// MouseUp releases a pointer button at window DIP coordinates.
func (h *Headless) MouseUp(x, y float32, button ...view.MouseButton) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventMouseUp, X: x, Y: y, Button: h.mouseButton(button)})
}

// Click queues a left-button click.
func (h *Headless) Click(x, y float32, button ...view.MouseButton) *Headless {
	b := h.mouseButton(button)
	h.MouseDown(x, y, b)
	return h.MouseUp(x, y, b)
}

// MouseWheel queues a wheel event at window DIP coordinates.
func (h *Headless) MouseWheel(x, y, deltaX, deltaY float32) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventMouseWheel, X: x, Y: y, DeltaX: deltaX, DeltaY: deltaY})
}

// KeyDown queues a key press.
func (h *Headless) KeyDown(code view.KeyCode, r rune, shift, ctrl, alt bool) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventKeyDown, Key: code, Rune: r, Shift: shift, Ctrl: ctrl, Alt: alt})
}

// KeyUp queues a key release.
func (h *Headless) KeyUp(code view.KeyCode, r rune, shift, ctrl, alt bool) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventKeyUp, Key: code, Rune: r, Shift: shift, Ctrl: ctrl, Alt: alt})
}

// TextInput queues committed text, including IME result strings.
func (h *Headless) TextInput(text string) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventTextInput, Text: text})
}

// Composition queues an IME composition update; empty text ends it.
func (h *Headless) Composition(text string, cursor int) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventComposition, Text: text, Cursor: cursor})
}

// DragEnter queues a file drag entering at window DIP coordinates.
func (h *Headless) DragEnter(paths []string, x, y float32) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventDragEnter, Paths: append([]string(nil), paths...), X: x, Y: y})
}

// DragOver queues a file drag moving at window DIP coordinates.
func (h *Headless) DragOver(paths []string, x, y float32) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventDragOver, Paths: append([]string(nil), paths...), X: x, Y: y})
}

// DragLeave ends a queued file drag.
func (h *Headless) DragLeave() *Headless {
	return h.enqueue(headless.Event{Type: headless.EventDragLeave})
}

// Drop queues a file drop at window DIP coordinates.
func (h *Headless) Drop(paths []string, x, y float32) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventDrop, Paths: append([]string(nil), paths...), X: x, Y: y})
}

// Resize changes the virtual window size in DIPs.
func (h *Headless) Resize(width, height int) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventResize, Width: width, Height: height})
}

// Drain processes queued work before the next queued event.
func (h *Headless) Drain() *Headless {
	return h.enqueue(headless.Event{Type: headless.EventSettle})
}

// Wait pumps work for duration, allowing timers and animation frames.
func (h *Headless) Wait(duration time.Duration) *Headless {
	return h.enqueue(headless.Event{Type: headless.EventWait, Duration: duration})
}

// UI configures and runs the application. Pass construction options to New,
// then call Run:
//
//	err := goview.New(
//		WithTitle("Counter"),
//		WithSize(460, 320),
//		WithRootWindow(func() goview.Window { return &MainWindow{} }),
//	).
