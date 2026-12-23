//go:build windows && (amd64 || arm64)

package win32

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/chuccp/go-view/async"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type sceneMeasureCanvas struct {
	measure *gdiCanvas
	partial bool
}

func newSceneMeasureCanvas(density float32, partial bool) (*sceneMeasureCanvas, error) {
	measure, err := newGDICanvas(1, 1, density)
	if err != nil {
		return nil, err
	}
	return &sceneMeasureCanvas{measure: measure, partial: partial}, nil
}

func (c *sceneMeasureCanvas) Save()                            {}
func (c *sceneMeasureCanvas) Restore()                         {}
func (c *sceneMeasureCanvas) Translate(float32, float32)       {}
func (c *sceneMeasureCanvas) Transform(view.Matrix)            {}
func (c *sceneMeasureCanvas) Alpha(float32)                    {}
func (c *sceneMeasureCanvas) ClipRect(view.Rect)               {}
func (c *sceneMeasureCanvas) ClipRoundRect(view.Rect, float32) {}
func (c *sceneMeasureCanvas) SupportsPartialPaint() bool       { return c != nil && c.partial }
func (c *sceneMeasureCanvas) DrawRect(view.Rect, view.Paint)   {}
func (c *sceneMeasureCanvas) DrawRoundRect(view.Rect, float32, view.Paint) {
}
func (c *sceneMeasureCanvas) DrawText(string, float32, float32, view.Paint) {}
func (c *sceneMeasureCanvas) DrawImage(*view.Image, view.Rect, view.Paint)  {}
func (c *sceneMeasureCanvas) FillPath(*view.Path, view.Paint)               {}
func (c *sceneMeasureCanvas) StrokePath(*view.Path, view.Paint)             {}
func (c *sceneMeasureCanvas) DrawLinearGradient(view.Rect, *view.LinearGradient, float32) {
}

func (c *sceneMeasureCanvas) MeasureText(text string, paint view.Paint) view.Size {
	if c == nil || c.measure == nil {
		return view.Size{}
	}
	return c.measure.MeasureText(text, paint)
}

func (c *sceneMeasureCanvas) dispose() {
	if c != nil && c.measure != nil {
		c.measure.dispose()
		c.measure = nil
	}
}

type sceneRenderLoop struct {
	window  *win32Window
	mailbox *view.SceneMailbox
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
	closed  bool

	mu                 sync.RWMutex
	renderer           canvasRenderer
	err                error
	latest             *view.FrameScene
	renderedGeneration uint64
	renderedWidth      float32
	renderedHeight     float32
	renderedDensity    float32
	telemetry          system.RenderTelemetry
}

func newSceneRenderLoop(window *win32Window) *sceneRenderLoop {
	return &sceneRenderLoop{
		window:  window,
		mailbox: view.NewSceneMailbox(),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
}

func (r *sceneRenderLoop) start() {
	if r == nil {
		return
	}
	async.Go(func() error {
		r.run()
		return nil
	})
}

func (r *sceneRenderLoop) publish(scene *view.FrameScene) bool {
	if r == nil {
		return false
	}
	return r.mailbox.Publish(scene)
}

func (r *sceneRenderLoop) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.done)
	hr, _, _ := procCoInitializeEx.Call(0, 0)
	if int32(uint32(hr)) < 0 {
		r.setError(fmt.Errorf("goview: renderer CoInitializeEx: HRESULT 0x%08x", uint32(hr)))
		return
	}
	defer procCoUninitialize.Call()
	stats := os.Getenv("GOUI_FRAME_STATS") != ""
	if stats {
		fmt.Fprintln(os.Stderr, "goview: scene renderer started")
	}
	var canvas windowCanvas
	defer func() {
		if canvas != nil {
			canvas.dispose()
		}
	}()
	for {
		select {
		case <-r.stop:
			return
		case <-r.mailbox.Notify():
		}
		for {
			scene := r.mailbox.Take()
			if scene == nil {
				break
			}
			r.mu.Lock()
			r.latest = scene
			r.mu.Unlock()
			if stats {
				fmt.Fprintf(os.Stderr, "goview: render scene generation=%d size=%.0fx%.0f\n", scene.Generation, scene.Width, scene.Height)
			}
			if r.window == nil || r.window.hwnd == 0 || scene.Width <= 0 || scene.Height <= 0 {
				continue
			}
			resize := canvas == nil ||
				absFloat32(canvas.metrics().width-scene.Width) >= 0.01 ||
				absFloat32(canvas.metrics().height-scene.Height) >= 0.01 ||
				absFloat32(canvas.metrics().density-scene.Scale) >= 0.001
			if resize {
				if resizable, ok := canvas.(interface {
					resizeSurface(float32, float32, float32) error
				}); ok {
					if err := resizable.resizeSurface(scene.Width, scene.Height, scene.Scale); err != nil {
						r.setError(err)
						if canvas != nil {
							canvas.dispose()
							canvas = nil
						}
					}
				} else if canvas != nil {
					canvas.dispose()
					canvas = nil
				}
			}
			if canvas == nil {
				if canvas != nil {
					canvas.dispose()
					canvas = nil
				}
				var next windowCanvas
				var err error
				if r.window.transparentGPU {
					next, err = newDCompositionCanvas(
						r.window.hwnd, scene.Width, scene.Height, scene.Scale, false,
					)
				} else if r.window.transparent {
					var layered *layeredCanvas
					layered, err = newLayeredCanvas(r.window.hwnd, scene.Width, scene.Height, scene.Scale)
					if err == nil {
						layered.opacity = r.window.currentOpacity()
						next = layered
					}
				} else {
					next, err = newWindowCanvas(r.window.hwnd, scene.Width, scene.Height, scene.Scale)
				}
				if err != nil {
					r.setError(err)
					continue
				}
				canvas = next
				r.setRenderer(canvas.renderer())
				if stats {
					info := canvas.renderer()
					fmt.Fprintf(os.Stderr, "goview: scene renderer backend=%s accelerated=%v\n", info.backend, info.accelerated)
				}
			}
			waitStarted := time.Now()
			if waiter, ok := canvas.(interface {
				waitFrame(<-chan struct{}) bool
			}); ok && !waiter.waitFrame(r.stop) {
				return
			}
			frameSlotWait := time.Since(waitStarted)
			started := time.Now()
			if layered, ok := canvas.(*layeredCanvas); ok {
				layered.opacity = r.window.currentOpacity()
			}
			replayDuration := time.Duration(0)
			replayed := r.renderedGeneration != scene.Generation || resize
			if replayed {
				canvas.beginFrame()
				if resize || scene.Kind == view.FrameStructural {
					// Structural frames can describe a completely different
					// view tree. A newly created or recreated GPU surface has
					// no retained pixels outside the damage region.
					scene.ReplayFull(canvas)
				} else {
					scene.Replay(canvas)
				}
				replayDuration = time.Since(started)
			}
			var hdc uintptr
			if dcCanvas, ok := canvas.(interface{ needsWindowDC() bool }); !ok || dcCanvas.needsWindowDC() {
				hdc, _, _ = procGetDC.Call(r.window.hwnd)
				if hdc == 0 {
					continue
				}
			}
			presentStarted := time.Now()
			ok := canvas.presentFrame(hdc)
			presentDuration := time.Since(presentStarted)
			if hdc != 0 {
				procReleaseDC.Call(r.window.hwnd, hdc)
			}
			if stats {
				fmt.Fprintf(
					os.Stderr,
					"goview: render scene generation=%d replay=%s present=%v reused=%v total=%s\n",
					scene.Generation,
					replayDuration,
					ok,
					!replayed,
					time.Since(started),
				)
			}
			if !ok {
				if stats {
					fmt.Fprintln(os.Stderr, "goview: scene renderer present failed")
				}
				canvas.dispose()
				canvas = nil
				procPostMessageW.Call(r.window.hwnd, wmAppRenderReset, 0, 0)
			} else {
				r.renderedGeneration = scene.Generation
				r.renderedWidth = scene.Width
				r.renderedHeight = scene.Height
				r.renderedDensity = scene.Scale
				r.mu.Lock()
				r.telemetry = system.RenderTelemetry{
					SceneGeneration: scene.Generation,
					FrameSlotWait:   frameSlotWait,
					Replay:          replayDuration,
					Present:         presentDuration,
					Total:           time.Since(started) + frameSlotWait,
					Replayed:        replayed,
					PresentReused:   !replayed,
				}
				r.mu.Unlock()
				if replayed {
					if d3dCanvas, ok := canvas.(*d3d11Canvas); ok && d3dCanvas.composition {
						updateTransparentHitRegion(r.window.hwnd, scene)
					}
				}
			}
		}
	}
}

func (r *sceneRenderLoop) repaint() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	scene := r.latest
	r.mu.RUnlock()
	if scene == nil {
		return false
	}
	return r.mailbox.Publish(scene)
}

func (r *sceneRenderLoop) setRenderer(renderer canvasRenderer) {
	r.mu.Lock()
	r.renderer = renderer
	r.mu.Unlock()
}

func (r *sceneRenderLoop) setError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "goview: scene renderer: %v\n", err)
	}
	r.mu.Lock()
	r.err = err
	r.mu.Unlock()
}

func (r *sceneRenderLoop) info() (canvasRenderer, error) {
	if r == nil {
		return canvasRenderer{}, nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.renderer, r.err
}

func (r *sceneRenderLoop) telemetrySnapshot() system.RenderTelemetry {
	if r == nil {
		return system.RenderTelemetry{}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.telemetry
}

func (r *sceneRenderLoop) close() bool {
	if r == nil {
		return true
	}
	r.once.Do(func() {
		r.mailbox.Close()
		close(r.stop)
		select {
		case <-r.done:
			r.closed = true
		case <-time.After(2 * time.Second):
			r.setError(fmt.Errorf("goview: renderer did not stop within 2s"))
		}
	})
	return r.closed
}
