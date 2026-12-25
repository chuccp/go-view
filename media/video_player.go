package media

import (
	"errors"
	"image"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/chuccp/go-view/event"
	mediaSurface "github.com/chuccp/go-view/media/surface"
)

var (
	// ErrUnsupported reports a backend without native media support.
	ErrUnsupported = errors.New("goview: native media playback is unsupported")
	// ErrClosed reports an operation after Close.
	ErrClosed = errors.New("goview: media player is closed")
	// ErrSurfaceWindow reports a Surface from another Window.
	ErrSurfaceWindow = errors.New("goview: media Surface belongs to another Window")
)

var nextMediaID atomic.Uint64

// mediaContext is the only Window capability a player needs. The Window
// exposes its internal attach/update/status/capture plumbing through the
// returned Host instead of adding those methods to Context itself.
type mediaContext interface {
	MediaHost() mediaSurface.Host
}

// VideoPlayer owns a native media session. It is not a View. Call
// BindSurface to display video, or leave it unbound for audio-only playback.
type VideoPlayer struct {
	host mediaSurface.Host
	id   uint64

	surface         mediaSurface.Surface
	surfaceRect     mediaSurface.Rect
	surfaceVisible  bool
	surfaceOverlays []mediaSurface.Rect
	source          string
	volume          float32
	muted           bool
	rate            float32
	aspect          AspectMode
	closed          bool
	revision        uint64
	events          *playbackEventHub

	stateObserved    bool
	lastState        PlaybackState
	lastWidth        int
	lastHeight       int
	completedEmitted bool
}

// NewVideoPlayer creates a Window-scoped native player. It does not create a
// View and does not require a Surface until video output is needed.
//
// The context is accepted as mediaContext so callers can pass the Window
// Context directly and tests can use a media bridge without constructing a
// native Window.
func NewVideoPlayer(ctx mediaContext) *VideoPlayer {
	return newVideoPlayer(ctx)
}

func newVideoPlayer(ctx mediaContext) *VideoPlayer {
	var host mediaSurface.Host
	if ctx != nil {
		host = ctx.MediaHost()
	}
	player := &VideoPlayer{
		host:   host,
		id:     nextMediaID.Add(1),
		volume: 1,
		rate:   1,
		aspect: AspectFit,
		events: &playbackEventHub{},
	}
	if reporter, ok := ctx.(panicReporter); ok {
		player.events.panicHandler = reporter.ReportPanic
	}
	return player
}

// BindSurface binds this player to a media Surface in the same Window.
// Playback can start before binding; video output begins at the current
// position.
func (p *VideoPlayer) BindSurface(surface mediaSurface.Surface) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	if surface == nil {
		return errors.New("goview: nil media Surface")
	}
	host := p.mediaHost()
	if host == nil || surface.MediaContextID() != host.ID() {
		return ErrSurfaceWindow
	}
	if p.surface == surface {
		return nil
	}
	p.UnbindSurface()
	p.surface = surface
	surface.SetSurfaceHandler(p)
	return p.sync(nil)
}

// UnbindSurface stops video output while preserving audio playback.
func (p *VideoPlayer) UnbindSurface() {
	if p == nil || p.surface == nil {
		return
	}
	surface := p.surface
	p.surface = nil
	p.surfaceRect = mediaSurface.Rect{}
	p.surfaceVisible = false
	p.surfaceOverlays = nil
	surface.ClearSurfaceHandler(p)
	_ = p.sync(nil)
}

// SurfaceAttached implements SurfaceHandler.
func (p *VideoPlayer) SurfaceAttached(mediaSurface.Surface) {}

// SurfaceUpdated implements SurfaceHandler.
func (p *VideoPlayer) SurfaceUpdated(
	surface mediaSurface.Surface,
	rect mediaSurface.Rect,
	visible bool,
) {
	if p == nil || p.closed || surface == nil || surface != p.surface {
		return
	}
	p.surfaceRect = rect
	p.surfaceVisible = visible
	_ = p.sync(nil)
}

// SurfaceDetached implements SurfaceHandler.
func (p *VideoPlayer) SurfaceDetached(surface mediaSurface.Surface) {
	if p == nil || p.closed || surface == nil || surface != p.surface {
		return
	}
	p.surfaceRect = mediaSurface.Rect{}
	p.surfaceVisible = false
	_ = p.sync(nil)
}

// SetSurfaceOverlays implements mediaSurface.SurfaceOverlayHandler. The
// view system discovers components painted above the video and passes their
// window-client rectangles so a native backend can clip the surface underneath.
func (p *VideoPlayer) SetSurfaceOverlays(surface mediaSurface.Surface, rects []mediaSurface.Rect) {
	if p == nil || p.closed || surface == nil || surface != p.surface {
		return
	}
	p.surfaceOverlays = append(p.surfaceOverlays[:0], rects...)
	_ = p.sync(nil)
}

// CaptureSurface implements SurfaceCaptureProvider.
func (p *VideoPlayer) CaptureSurface() (*image.RGBA, error) {
	if p == nil || p.closed || p.surface == nil {
		return nil, ErrUnsupported
	}
	if p.mediaHost() == nil {
		return nil, ErrUnsupported
	}
	return p.mediaHost().Capture(p.id)
}

// Load opens source without starting playback.
func (p *VideoPlayer) Load(source string) error {
	return p.open(source, false)
}

// Play opens source and starts native playback.
func (p *VideoPlayer) Play(source string) error {
	return p.open(source, true)
}

func (p *VideoPlayer) open(source string, autoplay bool) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return errors.New("goview: media source is required")
	}
	p.source = source
	return p.sync(map[string]any{
		"url":      mediaURL(source),
		"autoplay": autoplay,
		"volume":   p.volume,
		"muted":    p.muted,
		"rate":     p.rate,
		"aspect":   aspectName(p.aspect),
	})
}

// Pause pauses playback.
func (p *VideoPlayer) Pause() error { return p.command("pause") }

// Resume continues playback.
func (p *VideoPlayer) Resume() error { return p.command("play") }

// Stop pauses playback and returns to the beginning.
func (p *VideoPlayer) Stop() error { return p.command("stop") }

// Seek moves playback to position.
func (p *VideoPlayer) Seek(position time.Duration) error {
	if position < 0 {
		position = 0
	}
	return p.sync(map[string]any{"position": position.Seconds()})
}

// SetVolume sets output volume in the range 0..1.
func (p *VideoPlayer) SetVolume(volume float32) *VideoPlayer {
	if p != nil && !p.closed {
		p.volume = min(max(volume, 0), 1)
		_ = p.sync(map[string]any{"volume": p.volume})
	}
	return p
}

// SetMuted enables or disables audio output.
func (p *VideoPlayer) SetMuted(muted bool) *VideoPlayer {
	if p != nil && !p.closed {
		p.muted = muted
		_ = p.sync(map[string]any{"muted": muted})
	}
	return p
}

// SetPlaybackRate changes playback speed in the range 0.05..8.
func (p *VideoPlayer) SetPlaybackRate(rate float32) *VideoPlayer {
	if p != nil && !p.closed {
		p.rate = min(max(rate, 0.05), 8)
		_ = p.sync(map[string]any{"rate": p.rate})
	}
	return p
}

// SetAspectMode changes video fitting. It has no effect without a Surface.
func (p *VideoPlayer) SetAspectMode(mode AspectMode) *VideoPlayer {
	if p != nil && !p.closed {
		p.aspect = mode
		_ = p.sync(map[string]any{"aspect": aspectName(mode)})
	}
	return p
}

// AspectMode returns the current video fitting mode.
func (p *VideoPlayer) AspectMode() AspectMode {
	if p == nil {
		return AspectFit
	}
	return p.aspect
}

// Source returns the latest source.
func (p *VideoPlayer) Source() string {
	if p == nil {
		return ""
	}
	return p.source
}

// Status returns live native playback state.
func (p *VideoPlayer) Status() (PlaybackStatus, bool) {
	host := p.mediaHost()
	if p == nil || p.closed || host == nil {
		return PlaybackStatus{}, false
	}
	raw, ok := host.Status(p.id)
	status := PlaybackStatus{
		Position: raw.Position,
		Duration: raw.Duration,
		State:    PlaybackState(raw.State),
		Rate:     raw.Rate,
		Width:    raw.Width,
		Height:   raw.Height,
	}
	if ok {
		p.observeStatus(status)
	}
	return status, ok
}

// Position returns the current playback position when supported.
func (p *VideoPlayer) Position() (time.Duration, bool) {
	status, ok := p.Status()
	return status.Position, ok
}

// Duration returns the loaded media duration.
func (p *VideoPlayer) Duration() (time.Duration, bool) {
	status, ok := p.Status()
	if !ok || status.Duration <= 0 {
		return 0, false
	}
	return status.Duration, true
}

// Ready reports whether the native media surface has completed setup.
func (p *VideoPlayer) Ready() bool {
	host := p.mediaHost()
	return p != nil && !p.closed && host != nil && host.Ready(p.id)
}

// Close releases the native media session.
func (p *VideoPlayer) Close() {
	if p == nil || p.closed {
		return
	}
	p.UnbindSurface()
	p.closed = true
	if p.events != nil {
		p.events.clear()
	}
	if host := p.mediaHost(); host != nil {
		host.Detach(p.id)
	}
}

// OnStateChanged subscribes to playback transport changes.
//
// State events are observed whenever Status is queried.
func (p *VideoPlayer) OnStateChanged(fn func(PlaybackState)) event.Subscription {
	if p == nil || p.events == nil || fn == nil {
		return closedPlaybackSubscription()
	}
	return p.events.add(&playbackEventSubscription{
		kind:    playbackStateEvent,
		stateFn: fn,
	})
}

// OnCompleted subscribes to natural playback completion.
func (p *VideoPlayer) OnCompleted(fn func()) event.Subscription {
	if p == nil || p.events == nil || fn == nil {
		return closedPlaybackSubscription()
	}
	return p.events.add(&playbackEventSubscription{
		kind:   playbackCompletedEvent,
		doneFn: fn,
	})
}

// OnError subscribes to player command and backend errors.
func (p *VideoPlayer) OnError(fn func(error)) event.Subscription {
	if p == nil || p.events == nil || fn == nil {
		return closedPlaybackSubscription()
	}
	return p.events.add(&playbackEventSubscription{
		kind:    playbackErrorEvent,
		errorFn: fn,
	})
}

// OnVideoSizeChanged subscribes to decoded video dimensions.
func (p *VideoPlayer) OnVideoSizeChanged(fn func(width, height int)) event.Subscription {
	if p == nil || p.events == nil || fn == nil {
		return closedPlaybackSubscription()
	}
	return p.events.add(&playbackEventSubscription{
		kind:   playbackVideoSizeEvent,
		sizeFn: fn,
	})
}

func (p *VideoPlayer) command(command string) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	return p.sync(map[string]any{"command": command})
}

func (p *VideoPlayer) sync(props map[string]any) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	host := p.mediaHost()
	if host == nil {
		err := ErrUnsupported
		p.events.emitError(err)
		return err
	}
	p.revision++
	if props == nil {
		props = make(map[string]any)
	}
	props["_revision"] = p.revision
	props["_surface_overlays"] = append([]mediaSurface.Rect(nil), p.surfaceOverlays...)
	if !host.Update(
		p.id,
		"video",
		props,
		p.surfaceRect,
		p.surfaceVisible,
	) {
		err := ErrUnsupported
		p.events.emitError(err)
		return err
	}
	return nil
}

func (p *VideoPlayer) mediaHost() mediaSurface.Host {
	if p == nil {
		return nil
	}
	return p.host
}

func (p *VideoPlayer) observeStatus(status PlaybackStatus) {
	if p == nil || p.events == nil {
		return
	}
	if !p.stateObserved || status.State != p.lastState {
		p.stateObserved = true
		p.lastState = status.State
		p.events.emitState(status.State)
	}
	if status.Width > 0 && status.Height > 0 &&
		(status.Width != p.lastWidth || status.Height != p.lastHeight) {
		p.lastWidth, p.lastHeight = status.Width, status.Height
		p.events.emitVideoSize(status.Width, status.Height)
	}
	completed := status.State == PlaybackStopped && status.Duration > 0 &&
		status.Position >= status.Duration-500*time.Millisecond
	if completed && !p.completedEmitted {
		p.completedEmitted = true
		p.events.emitCompleted()
	} else if !completed {
		p.completedEmitted = false
	}
}

func closedPlaybackSubscription() event.Subscription {
	return &playbackEventSubscription{closed: true}
}

func aspectName(mode AspectMode) string {
	switch mode {
	case AspectFill:
		return "fill"
	case AspectStretch:
		return "stretch"
	default:
		return "fit"
	}
}

func mediaURL(source string) string {
	if strings.Contains(source, "://") || strings.HasPrefix(source, "data:") {
		return source
	}
	path := source
	if absolute, err := filepath.Abs(source); err == nil {
		path = absolute
	}
	path = filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}
