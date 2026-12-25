package media

import (
	"image"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/chuccp/go-view/event"
	mediaSurface "github.com/chuccp/go-view/media/surface"
)

type mediaTestContext struct {
	attachID uint64
	kind     string
	props    map[string]any
	rect     mediaSurface.Rect
	visible  bool
	updates  int
	detaches int
	status   mediaSurface.Status
	statusOK bool
	captures int
}

func (c *mediaTestContext) MediaHost() mediaSurface.Host { return c }

func (c *mediaTestContext) ID() uint64 { return 1 }

func (c *mediaTestContext) Update(
	id uint64,
	kind string,
	props map[string]any,
	rect mediaSurface.Rect,
	visible bool,
) bool {
	c.updates++
	c.attachID, c.kind, c.props = id, kind, cloneProps(props)
	c.rect, c.visible = rect, visible
	return true
}

func (c *mediaTestContext) Detach(id uint64) {
	c.detaches++
	c.attachID = id
}

func (c *mediaTestContext) Ready(id uint64) bool {
	return id == c.attachID
}

func (c *mediaTestContext) Status(id uint64) (mediaSurface.Status, bool) {
	if id != c.attachID {
		return mediaSurface.Status{}, false
	}
	return c.status, c.statusOK
}

func (c *mediaTestContext) Capture(uint64) (*image.RGBA, error) {
	c.captures++
	return image.NewRGBA(image.Rect(0, 0, 2, 2)), nil
}

func cloneProps(props map[string]any) map[string]any {
	out := make(map[string]any, len(props))
	for key, value := range props {
		out[key] = value
	}
	return out
}

type mediaTestSurface struct {
	ctx     mediaContext
	handler mediaSurface.SurfaceHandler
}

func (s *mediaTestSurface) MediaContextID() uint64 { return s.ctx.MediaHost().ID() }

func (s *mediaTestSurface) SetSurfaceHandler(handler mediaSurface.SurfaceHandler) {
	s.handler = handler
	handler.SurfaceAttached(s)
}

func (s *mediaTestSurface) ClearSurfaceHandler(handler mediaSurface.SurfaceHandler) bool {
	if s.handler != handler {
		return false
	}
	s.handler.SurfaceDetached(s)
	s.handler = nil
	return true
}

func (s *mediaTestSurface) CaptureSurface() (*image.RGBA, error) {
	provider, ok := s.handler.(mediaSurface.SurfaceCaptureProvider)
	if !ok {
		return nil, ErrUnsupported
	}
	return provider.CaptureSurface()
}

func TestVideoPlayerCanPlayAudioWithoutSurface(t *testing.T) {
	ctx := &mediaTestContext{}
	video := newVideoPlayer(ctx)
	defer video.Close()

	source := filepath.Join(t.TempDir(), "track.mp3")
	if err := video.Play(source); err != nil {
		t.Fatal(err)
	}
	if ctx.kind != "video" {
		t.Fatalf("native kind = %q", ctx.kind)
	}
	if got, _ := ctx.props["url"].(string); got != mediaURL(source) {
		t.Fatalf("URL = %q, want %q", got, mediaURL(source))
	}
	if autoplay, _ := ctx.props["autoplay"].(bool); !autoplay {
		t.Fatal("autoplay was not requested")
	}
	if ctx.visible || ctx.rect != (mediaSurface.Rect{}) {
		t.Fatalf("audio-only surface = %v visible=%v", ctx.rect, ctx.visible)
	}
}

func TestVideoPlayerCanLoadWithoutAutoplay(t *testing.T) {
	ctx := &mediaTestContext{}
	video := newVideoPlayer(ctx)
	defer video.Close()

	source := filepath.Join(t.TempDir(), "clip.mp4")
	if err := video.Load(source); err != nil {
		t.Fatal(err)
	}
	if got, _ := ctx.props["url"].(string); got != mediaURL(source) {
		t.Fatalf("URL = %q, want %q", got, mediaURL(source))
	}
	if autoplay, ok := ctx.props["autoplay"].(bool); !ok || autoplay {
		t.Fatalf("autoplay = %v, want false", ctx.props["autoplay"])
	}
}

func TestAudioPlayerCanLoadWithoutAutoplay(t *testing.T) {
	ctx := &mediaTestContext{}
	audio := newAudioPlayer(ctx)
	defer audio.Close()

	source := filepath.Join(t.TempDir(), "asr.wav")
	if err := audio.Load(source); err != nil {
		t.Fatal(err)
	}
	if got, _ := ctx.props["url"].(string); got != mediaURL(source) {
		t.Fatalf("URL = %q, want %q", got, mediaURL(source))
	}
	if autoplay, ok := ctx.props["autoplay"].(bool); !ok || autoplay {
		t.Fatalf("autoplay = %v, want false", ctx.props["autoplay"])
	}
}

func TestVideoPlayerBindsAndUnbindsSurface(t *testing.T) {
	ctx := &mediaTestContext{}
	video := newVideoPlayer(ctx)
	defer video.Close()
	surface := &mediaTestSurface{ctx: ctx}

	if err := video.BindSurface(surface); err != nil {
		t.Fatal(err)
	}
	if surface.handler == nil {
		t.Fatal("SurfaceView does not have a driver")
	}

	rect := mediaSurface.Rect{Left: 10, Top: 20, Right: 330, Bottom: 200}
	video.SurfaceUpdated(surface, rect, true)
	if ctx.rect != rect || !ctx.visible {
		t.Fatalf("surface update = %+v visible=%v", ctx.rect, ctx.visible)
	}

	video.UnbindSurface()
	if surface.handler != nil {
		t.Fatal("SurfaceView still has a driver")
	}
	if ctx.visible {
		t.Fatal("video surface remained visible after unbind")
	}
}

func TestVideoPlayerForwardsSurfaceOverlayRects(t *testing.T) {
	ctx := &mediaTestContext{}
	video := newVideoPlayer(ctx)
	defer video.Close()
	surface := &mediaTestSurface{ctx: ctx}
	if err := video.BindSurface(surface); err != nil {
		t.Fatal(err)
	}
	hole := mediaSurface.Rect{Left: 13, Top: 151, Right: 111, Bottom: 189}
	video.SetSurfaceOverlays(surface, []mediaSurface.Rect{hole})
	got, ok := ctx.props["_surface_overlays"].([]mediaSurface.Rect)
	if !ok || len(got) != 1 || got[0] != hole {
		t.Fatalf("surface overlay props = %#v", ctx.props["_surface_overlays"])
	}
	video.SetSurfaceOverlays(surface, nil)
	got, ok = ctx.props["_surface_overlays"].([]mediaSurface.Rect)
	if !ok || len(got) != 0 {
		t.Fatalf("cleared surface overlay props = %#v", ctx.props["_surface_overlays"])
	}
}

func TestVideoPlayerStatusAndSurfaceCapture(t *testing.T) {
	ctx := &mediaTestContext{
		statusOK: true,
		status: mediaSurface.Status{
			Position: 12 * time.Second,
			Duration: time.Minute,
			State:    uint8(PlaybackPlaying),
			Rate:     1.25,
		},
	}
	video := newVideoPlayer(ctx)
	defer video.Close()
	surface := &mediaTestSurface{ctx: ctx}
	if err := video.BindSurface(surface); err != nil {
		t.Fatal(err)
	}

	status, ok := video.Status()
	if !ok || status.Position != 12*time.Second || status.Rate != 1.25 {
		t.Fatalf("status = %+v, %v", status, ok)
	}
	if _, err := surface.CaptureSurface(); err != nil {
		t.Fatal(err)
	}
	if ctx.captures != 1 {
		t.Fatalf("capture calls = %d", ctx.captures)
	}
}

func TestAudioPlayerIsNotViewAndUsesNoSurface(t *testing.T) {
	ctx := &mediaTestContext{}
	audio := newAudioPlayer(ctx)
	defer audio.Close()

	if _, ok := reflect.TypeOf(audio).MethodByName("BaseView"); ok {
		t.Fatal("AudioPlayer unexpectedly exposes the View interface")
	}
	if err := audio.Play("https://example.com/audio.mp3"); err != nil {
		t.Fatal(err)
	}
	if ctx.visible || ctx.rect != (mediaSurface.Rect{}) {
		t.Fatalf("audio surface = %v visible=%v", ctx.rect, ctx.visible)
	}
}

func TestPlaybackEventsFromStatusSnapshots(t *testing.T) {
	ctx := &mediaTestContext{
		statusOK: true,
		status: mediaSurface.Status{
			Position: time.Second,
			Duration: 10 * time.Second,
			State:    uint8(PlaybackPlaying),
			Rate:     1,
			Width:    1280,
			Height:   720,
		},
	}
	video := newVideoPlayer(ctx)
	defer video.Close()
	if err := video.Play("track.mp4"); err != nil {
		t.Fatal(err)
	}

	var states []PlaybackState
	stateSub := video.OnStateChanged(func(state PlaybackState) {
		states = append(states, state)
	})
	defer stateSub.Cancel()
	var sizes [][2]int
	sizeSub := video.OnVideoSizeChanged(func(width, height int) {
		sizes = append(sizes, [2]int{width, height})
	})
	defer sizeSub.Cancel()
	completed := 0
	completeSub := video.OnCompleted(func() { completed++ })
	defer completeSub.Cancel()

	_, _ = video.Status()
	if len(states) != 1 || states[0] != PlaybackPlaying ||
		len(sizes) != 1 || sizes[0] != [2]int{1280, 720} {
		t.Fatalf("states=%v sizes=%v", states, sizes)
	}

	ctx.status.State = uint8(PlaybackPaused)
	ctx.status.Position = 4 * time.Second
	_, _ = video.Status()
	if len(states) != 2 || states[1] != PlaybackPaused {
		t.Fatalf("states after pause = %v", states)
	}

	ctx.status.State = uint8(PlaybackStopped)
	ctx.status.Position = ctx.status.Duration
	_, _ = video.Status()
	if completed != 1 {
		t.Fatalf("completed events = %d", completed)
	}

	if !stateSub.Pause() || stateSub.State() != event.SubscriptionPaused {
		t.Fatalf("state subscription = %v", stateSub.State())
	}
}
