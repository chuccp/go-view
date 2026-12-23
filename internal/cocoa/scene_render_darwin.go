//go:build darwin

package cocoa

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/chuccp/go-view/async"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

type sceneMeasureCanvas struct {
	measure *bitmapCanvas
	partial bool
}

func newSceneMeasureCanvas(scale float32, partial bool) *sceneMeasureCanvas {
	return &sceneMeasureCanvas{
		measure: newBitmapCanvas(1, 1, float64(scale)),
		partial: partial,
	}
}

func (c *sceneMeasureCanvas) Save()                            {}
func (c *sceneMeasureCanvas) Restore()                         {}
func (c *sceneMeasureCanvas) Translate(float32, float32)       {}
func (c *sceneMeasureCanvas) Transform(view.Matrix)            {}
func (c *sceneMeasureCanvas) Alpha(float32)                    {}
func (c *sceneMeasureCanvas) ClipRect(view.Rect)               {}
func (c *sceneMeasureCanvas) ClipRoundRect(view.Rect, float32) {}
func (c *sceneMeasureCanvas) SupportsPartialPaint() bool       { return c != nil && c.partial }
func (c *sceneMeasureCanvas) DrawRect(view.Rect, view.Paint) {
}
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

// metalSceneLoop keeps the AppKit UI thread out of Metal replay and encode.
// FrameScene is immutable, so the renderer never reads the View tree.
type metalSceneLoop struct {
	window   *cocoaWindow
	renderer *metalRenderer
	mailbox  *view.SceneMailbox
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once
}

func newMetalSceneLoop(window *cocoaWindow, renderer *metalRenderer) *metalSceneLoop {
	return &metalSceneLoop{
		window:   window,
		renderer: renderer,
		mailbox:  view.NewSceneMailbox(),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

func (l *metalSceneLoop) start() {
	if l == nil {
		return
	}
	async.Go(func() error {
		l.run()
		return nil
	})
}

func (l *metalSceneLoop) publish(scene *view.FrameScene) bool {
	if l == nil {
		return false
	}
	return l.mailbox.Publish(scene)
}

func (l *metalSceneLoop) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(l.done)
	stats := os.Getenv("GOUI_FRAME_STATS") != ""
	if stats {
		fmt.Fprintln(os.Stderr, "goview: Metal scene renderer started")
	}
	var lastRetry time.Time
	for {
		select {
		case <-l.stop:
			return
		case <-l.mailbox.Notify():
		}
		for {
			scene := l.mailbox.Take()
			if scene == nil {
				break
			}
			started := time.Now()
			ok := l.renderer.RenderScene(scene)
			if stats {
				fmt.Fprintf(
					os.Stderr,
					"goview: Metal scene generation=%d commands=%d present=%v total=%s\n",
					scene.Generation,
					scene.CommandCount(),
					ok,
					time.Since(started),
				)
			}
			if !ok && l.window != nil && l.window.view != 0 &&
				time.Since(lastRetry) >= 100*time.Millisecond {
				lastRetry = time.Now()
				performOnMainThread(l.window.view, "goUIInvalidate:")
			}
		}
	}
}

func (l *metalSceneLoop) close() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		l.mailbox.Close()
		close(l.stop)
		select {
		case <-l.done:
		case <-time.After(500 * time.Millisecond):
		}
	})
}

func (r *metalRenderer) RenderScene(scene *view.FrameScene) bool {
	if r == nil || r.queue == 0 || scene == nil || scene.Width <= 0 || scene.Height <= 0 {
		return false
	}
	presented := false
	withMetalPool(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		defer r.releaseFramePathTextures()
		sample := metalFrameSample{
			culled:  r.culledDraws,
			split:   r.splitDraws,
			started: time.Now(),
		}
		if r.frameStats.enabled {
			r.renderFrame++
			sample.frame = r.renderFrame
			defer func() {
				sample.culled = r.culledDraws - sample.culled
				sample.split = r.splitDraws - sample.split
				r.logFrame(sample)
			}()
		}
		r.refreshSpecializedPipelines()
		if math.Abs(float64(r.width-scene.Width)) >= 0.01 ||
			math.Abs(float64(r.height-scene.Height)) >= 0.01 ||
			math.Abs(float64(r.scale-scene.Scale)) >= 0.001 {
			metalDebug(
				"scene size mismatch scene=%vx%v@%v renderer=%vx%v@%v",
				scene.Width,
				scene.Height,
				scene.Scale,
				r.width,
				r.height,
				r.scale,
			)
			return
		}
		drawable := r.acquireDrawable()
		if drawable == 0 {
			metalDebug("scene drawable unavailable generation=%d", scene.Generation)
			return
		}
		sample.drawable = time.Since(sample.started)
		presented = r.renderDrawableScene(scene, drawable, &sample)
	})
	return presented
}

func (r *metalRenderer) renderDrawableScene(
	scene *view.FrameScene,
	drawable uintptr,
	sample *metalFrameSample,
) bool {
	defer r.prefetcher.prefetch()
	if r.prefetcher != nil {
		defer sendID(objc.ID(drawable), "release")
	}
	target := sendRet0(drawable, r.selDrawableTexture)
	if target == 0 {
		return false
	}
	drawableState := r.drawables[target]
	known := drawableState != nil
	pending, pendingFull, hasPending := r.pendingDamage(drawableState)
	needsContent := !r.paintedFramesSet() || scene.Generation != r.sourceGeneration
	if !needsContent && known && !hasPending {
		if r.present(drawable) {
			r.presentReuse++
			sample.presentReused = true
			return true
		}
		return false
	}
	if !needsContent && r.snapshot.valid {
		r.renderSnapshotReuse(drawable, target, drawableState, sample)
		return true
	}
	canvas := r.paintSceneContent(
		scene,
		known,
		needsContent,
		pending,
		pendingFull,
		hasPending,
		sample,
	)
	if len(canvas.commands) == 0 {
		r.clearEmptyFrame(drawable, target, known)
		r.sourceGeneration = scene.Generation
		return true
	}
	r.encodePaintedFrame(drawable, target, known, canvas, needsContent, sample)
	r.sourceGeneration = scene.Generation
	r.compactDamage()
	r.trimTextures()
	r.debugFrameStats()
	return true
}

func (r *metalRenderer) paintSceneContent(
	scene *view.FrameScene,
	known, needsContent bool,
	pending []view.Rect,
	pendingFull, hasPending bool,
	sample *metalFrameSample,
) *metalWindowCanvas {
	partial := known && needsContent && scene.Partial && !r.transparent
	r.frameCanvas = metalWindowCanvas{
		renderer:     r,
		state:        metalCanvasState{clip: view.Rect{Right: r.width, Bottom: r.height}},
		allowPartial: partial,
		pending:      pending,
		pendingFull:  pendingFull,
		hasPending:   hasPending,
		commands:     r.frameCanvas.commands[:0],
		instances:    r.frameCanvas.instances[:0],
	}
	canvas := &r.frameCanvas
	if partial {
		canvas.SetDirtyRegions([]view.Rect{scene.Damage}, true)
	} else {
		canvas.SetDirtyRegions(nil, false)
	}
	started := time.Now()
	scene.Replay(canvas)
	sample.view = time.Since(started)
	r.paintedFrames++
	r.flushLayerRenders()
	return canvas
}
