package view

import (
	"context"
	"fmt"
	"sync"

	"github.com/chuccp/go-view/async"
)

// ImageSource supplies an image sized for its current display bounds.
// Width and height are physical pixels after applying window density.
type ImageSource interface {
	CacheKey() string
	Load(ctx context.Context, width, height int) (*Image, error)
}

// ImageSizingSource optionally normalizes requested display dimensions. It is
// useful when several view sizes share one physical thumbnail size.
type ImageSizingSource interface {
	ResolveSize(width, height int) (int, int)
}

// ImageSourceFunc adapts functions to ImageSource.
type ImageSourceFunc struct {
	Key      string
	LoadFunc func(context.Context, int, int) (*Image, error)
}

func (source ImageSourceFunc) CacheKey() string {
	return source.Key
}

func (source ImageSourceFunc) Load(ctx context.Context, width, height int) (*Image, error) {
	if source.LoadFunc == nil {
		return nil, fmt.Errorf("view: nil image load function")
	}
	return source.LoadFunc(ctx, width, height)
}

// ImageLoader coordinates asynchronous ImageSource loads and keeps a bounded
// in-memory cache keyed by source identity and decoded size.
type ImageLoader struct {
	mu         sync.Mutex
	maxEntries int
	entries    map[string]*Image
	order      []string
	pending    map[string]*imageLoad
	pool       *async.Pool
}

type imageLoad struct {
	done      chan struct{}
	once      sync.Once
	callbacks []func(*Image, error)
	image     *Image
	err       error
}

// NewImageLoader creates an image loader. maxEntries defaults to 128.
func NewImageLoader(maxEntries int) *ImageLoader {
	return NewImageLoaderWithPool(maxEntries, DefaultImagePool)
}

// NewImageLoaderWithPool creates an image loader backed by pool.
func NewImageLoaderWithPool(maxEntries int, pool *async.Pool) *ImageLoader {
	if maxEntries <= 0 {
		maxEntries = 128
	}
	if pool == nil {
		pool = DefaultImagePool
	}
	return &ImageLoader{
		maxEntries: maxEntries,
		entries:    make(map[string]*Image),
		pending:    make(map[string]*imageLoad),
		pool:       pool,
	}
}

// DefaultImagePool bounds all image I/O launched by shared image loaders.
var DefaultImagePool = async.NewPool(4, 256)

// DefaultImageLoader is used by ImageView when no loader is configured.
var DefaultImageLoader = NewImageLoader(128)

// Load returns a cached image or submits one source load to the image pool.
// ctx should be the owning View's lifecycle context. The callback runs on a
// pool worker and may only store thread-safe display state.
func (loader *ImageLoader) Load(
	ctx context.Context,
	source ImageSource,
	width, height int,
	callback func(*Image, error),
) {
	if loader == nil || source == nil || width <= 0 || height <= 0 || ctx == nil {
		if callback != nil {
			callback(nil, fmt.Errorf("view: invalid image load request"))
		}
		return
	}
	if sizing, ok := source.(ImageSizingSource); ok {
		width, height = sizing.ResolveSize(width, height)
		if width <= 0 || height <= 0 {
			if callback != nil {
				callback(nil, fmt.Errorf("view: invalid normalized image size"))
			}
			return
		}
	}
	key := fmt.Sprintf("%s@%dx%d", source.CacheKey(), width, height)
	loader.mu.Lock()
	if image, ok := loader.entries[key]; ok {
		loader.mu.Unlock()
		if callback != nil {
			callback(image, nil)
		}
		return
	}
	if load := loader.pending[key]; load != nil {
		load.callbacks = append(load.callbacks, callback)
		loader.mu.Unlock()
		return
	}
	load := loader.startLocked(key, source, width, height, callback)
	loader.mu.Unlock()
	loader.finishAsync(ctx, key, source, width, height, load)
}

func (loader *ImageLoader) loadSync(
	ctx context.Context,
	source ImageSource,
	width, height int,
) (*Image, error) {
	if loader == nil || source == nil || width <= 0 || height <= 0 || ctx == nil {
		return nil, fmt.Errorf("view: invalid image load request")
	}
	if sizing, ok := source.(ImageSizingSource); ok {
		width, height = sizing.ResolveSize(width, height)
		if width <= 0 || height <= 0 {
			return nil, fmt.Errorf("view: invalid normalized image size")
		}
	}
	key := fmt.Sprintf("%s@%dx%d", source.CacheKey(), width, height)
	loader.mu.Lock()
	if image, ok := loader.entries[key]; ok {
		loader.mu.Unlock()
		return image, nil
	}
	load := loader.pending[key]
	if load == nil {
		load = loader.startLocked(key, source, width, height, nil)
		loader.mu.Unlock()
		loader.performLoad(ctx, key, source, width, height, load)
		return load.image, load.err
	} else {
		loader.mu.Unlock()
	}
	select {
	case <-load.done:
		return load.image, load.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (loader *ImageLoader) startLocked(
	key string,
	source ImageSource,
	width, height int,
	callback func(*Image, error),
) *imageLoad {
	load := &imageLoad{
		done:      make(chan struct{}),
		callbacks: []func(*Image, error){callback},
	}
	loader.pending[key] = load
	return load
}

func (loader *ImageLoader) finishAsync(
	ctx context.Context,
	key string,
	source ImageSource,
	width, height int,
	load *imageLoad,
) {
	if err := loader.pool.Submit(ctx, func() {
		loader.performLoad(ctx, key, source, width, height, load)
	}); err != nil {
		loader.completeLoad(key, load, nil, err)
	}
}

func (loader *ImageLoader) performLoad(
	ctx context.Context,
	key string,
	source ImageSource,
	width, height int,
	load *imageLoad,
) {
	var image *Image
	var err error
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("view: image load panic: %v", recovered)
			image = nil
		}
		loader.completeLoad(key, load, image, err)
	}()
	image, err = source.Load(ctx, width, height)
	if err == nil && image == nil {
		err = fmt.Errorf("view: image source returned nil")
	}
}

func (loader *ImageLoader) completeLoad(key string, load *imageLoad, image *Image, err error) {
	if load == nil {
		return
	}
	load.once.Do(func() {
		loader.mu.Lock()
		load.image = image
		load.err = err
		callbacks := load.callbacks
		load.callbacks = nil
		delete(loader.pending, key)
		if err == nil && image != nil {
			loader.putLocked(key, image)
		}
		loader.mu.Unlock()
		close(load.done)
		for _, done := range callbacks {
			if done != nil {
				done(image, err)
			}
		}
	})
}

// Clear drops all cached bitmaps while allowing in-flight loads to finish.
func (loader *ImageLoader) Clear() {
	if loader == nil {
		return
	}
	loader.mu.Lock()
	loader.entries = make(map[string]*Image)
	loader.order = nil
	loader.mu.Unlock()
}

func (loader *ImageLoader) putLocked(key string, image *Image) {
	loader.entries[key] = image
	loader.order = append(loader.order, key)
	for len(loader.order) > loader.maxEntries {
		oldest := loader.order[0]
		loader.order = loader.order[1:]
		if oldest != key {
			delete(loader.entries, oldest)
		}
	}
}
