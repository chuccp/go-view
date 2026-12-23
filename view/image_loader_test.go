package view

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type sizedTestImageSource struct {
	width, height int
	loads         *atomic.Int32
}

func (*sizedTestImageSource) CacheKey() string { return "sized" }
func (source *sizedTestImageSource) ResolveSize(int, int) (int, int) {
	return source.width, source.height
}
func (source *sizedTestImageSource) Load(context.Context, int, int) (*Image, error) {
	source.loads.Add(1)
	return NewImage(4, 4), nil
}

func TestImageLoaderCachesBySourceAndDisplaySize(t *testing.T) {
	loader := NewImageLoader(4)
	var loads atomic.Int32
	source := ImageSourceFunc{
		Key: "image",
		LoadFunc: func(context.Context, int, int) (*Image, error) {
			loads.Add(1)
			return NewImage(8, 8), nil
		},
	}
	first := make(chan *Image, 1)
	loader.Load(context.Background(), source, 100, 60, func(image *Image, err error) {
		if err != nil {
			t.Error(err)
		}
		first <- image
	})
	select {
	case image := <-first:
		if image == nil {
			t.Fatal("first load returned nil")
		}
	case <-time.After(time.Second):
		t.Fatal("first load timed out")
	}

	second := make(chan *Image, 1)
	loader.Load(context.Background(), source, 100, 60, func(image *Image, _ error) { second <- image })
	select {
	case <-second:
	case <-time.After(time.Second):
		t.Fatal("cached load timed out")
	}
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want 1", loads.Load())
	}

	third := make(chan struct{}, 1)
	loader.Load(context.Background(), source, 200, 120, func(*Image, error) { third <- struct{}{} })
	select {
	case <-third:
	case <-time.After(time.Second):
		t.Fatal("display-size load timed out")
	}
	if loads.Load() != 2 {
		t.Fatalf("loads after size change = %d, want 2", loads.Load())
	}
}

type cancelTestImageSource struct {
	started  chan struct{}
	canceled chan struct{}
}

func (*cancelTestImageSource) CacheKey() string { return "cancel-source" }
func (source *cancelTestImageSource) Load(ctx context.Context, _, _ int) (*Image, error) {
	close(source.started)
	<-ctx.Done()
	close(source.canceled)
	return nil, ctx.Err()
}

func TestImageViewCancelsSupersededSourceRequest(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 120, 80)
	source := &cancelTestImageSource{
		started:  make(chan struct{}),
		canceled: make(chan struct{}),
	}
	imageView := NewImageView(ctx)
	imageView.SetImageSource(source)
	imageView.SetSize(40, 40)
	root.SetContent(imageView)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	select {
	case <-source.started:
	case <-time.After(time.Second):
		t.Fatal("image request did not start")
	}
	imageView.SetImage(nil)
	select {
	case <-source.canceled:
	case <-time.After(time.Second):
		t.Fatal("superseded image request was not cancelled")
	}
}

func TestImageViewLoadsForPhysicalDisplayBounds(t *testing.T) {
	ctx := &testContext{density: 2}
	host := NewViewHost(ctx, 100, 50, nil)
	imageView := NewImageView(ctx)
	imageView.SetScaleType(ImageScaleFill)
	imageView.SetImageLoader(NewImageLoader(4))
	var width, height atomic.Int32
	imageView.SetImageSource(ImageSourceFunc{
		Key: "display-sized",
		LoadFunc: func(_ context.Context, requestedWidth, requestedHeight int) (*Image, error) {
			width.Store(int32(requestedWidth))
			height.Store(int32(requestedHeight))
			return NewImage(20, 10), nil
		},
	})
	loaded := make(chan struct{}, 1)
	imageView.OnImageLoaded(func(*ImageView, *Image) { loaded <- struct{}{} })
	host.SetContentView(imageView)
	host.Paint(&fakeCanvas{})

	select {
	case <-loaded:
	case <-time.After(time.Second):
		t.Fatal("display image load timed out")
	}
	if width.Load() != 200 || height.Load() != 100 {
		t.Fatalf("requested size = %dx%d, want 200x100", width.Load(), height.Load())
	}
}

func TestImageLoaderNormalizesSourceDisplaySize(t *testing.T) {
	var loads atomic.Int32
	source := &sizedTestImageSource{width: 320, height: 180, loads: &loads}
	loader := NewImageLoader(4)
	done := make(chan struct{}, 1)
	loader.Load(context.Background(), source, 131, 90, func(*Image, error) { done <- struct{}{} })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("normalized load timed out")
	}
	cached := make(chan struct{}, 1)
	loader.Load(context.Background(), source, 263, 180, func(*Image, error) { cached <- struct{}{} })
	select {
	case <-cached:
	case <-time.After(time.Second):
		t.Fatal("normalized cached load timed out")
	}
	if loads.Load() != 1 {
		t.Fatalf("loads = %d, want one shared normalized request", loads.Load())
	}
}
