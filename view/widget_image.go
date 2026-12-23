package view

import (
	"context"
	"fmt"
	"math"
	"sync"
)

// ImageScaleType controls how an ImageView fits its image into its bounds.
type ImageScaleType uint8

const (
	// ImageScaleFit scales the image to fit inside the view, preserving aspect
	// ratio and leaving empty space on one axis. This is the default.
	ImageScaleFit ImageScaleType = iota
	// ImageScaleStretch fills the view and ignores the aspect ratio.
	ImageScaleStretch
	// ImageScaleFill fills the view, preserving aspect ratio and clipping the
	// overflow.
	ImageScaleFill
	// ImageScaleCenter draws the image at its natural size, centered.
	ImageScaleCenter
)

// ImageView displays a bitmap. The default scale type preserves aspect ratio.
type ImageView struct {
	*View
	mu                 sync.RWMutex
	image              *Image
	scale              ImageScaleType
	source             ImageSource
	loader             *ImageLoader
	requestGeneration  uint64
	requestCancel      context.CancelFunc
	requestWidth       int
	requestHeight      int
	loading            bool
	sourceErr          error
	onSourceLoaded     func(*ImageView, *Image)
	onSourceLoadFailed func(*ImageView, error)
}

// NewImageView creates an empty image view.
func NewImageView(ctx Context, image ...*Image) *ImageView {
	v := &ImageView{scale: ImageScaleFit}
	v.View = NewCustomView(ctx, v)
	if len(image) > 0 {
		v.image = image[0]
	}
	return v
}

// SetImage changes the bitmap. It queues layout and draw work.
func (v *ImageView) SetImage(image *Image) *ImageView {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	cancel := v.requestCancel
	v.requestCancel = nil
	v.image = image
	v.source = nil
	v.requestGeneration++
	v.requestWidth = 0
	v.requestHeight = 0
	v.loading = false
	v.sourceErr = nil
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	v.requestStateRefresh(true)
	return v
}

// SetImageSource enables visibility-aware, display-sized asynchronous loading.
// Existing images are cleared so the source result can replace them.
func (v *ImageView) SetImageSource(source ImageSource) *ImageView {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	cancel := v.requestCancel
	v.requestCancel = nil
	v.source = source
	v.image = nil
	v.sourceErr = nil
	v.loading = false
	v.requestGeneration++
	v.requestWidth = 0
	v.requestHeight = 0
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	v.requestStateRefresh(true)
	return v
}

// SetImageLoader overrides the shared default loader for this view.
func (v *ImageView) SetImageLoader(loader *ImageLoader) *ImageView {
	if v != nil {
		v.mu.Lock()
		v.loader = loader
		v.mu.Unlock()
	}
	return v
}

// ReloadImage discards the current displayed bitmap and requests the source
// again on the next draw.
func (v *ImageView) ReloadImage() *ImageView {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	cancel := v.requestCancel
	v.requestCancel = nil
	v.image = nil
	v.requestGeneration++
	v.requestWidth = 0
	v.requestHeight = 0
	v.loading = false
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	v.requestStateRefresh(true)
	return v
}

// OnImageLoaded registers a callback invoked after a source load succeeds.
func (v *ImageView) OnImageLoaded(fn func(*ImageView, *Image)) *ImageView {
	if v != nil {
		v.mu.Lock()
		v.onSourceLoaded = fn
		v.mu.Unlock()
	}
	return v
}

// OnImageLoadError registers a callback invoked after a source load fails.
func (v *ImageView) OnImageLoadError(fn func(*ImageView, error)) *ImageView {
	if v != nil {
		v.mu.Lock()
		v.onSourceLoadFailed = fn
		v.mu.Unlock()
	}
	return v
}

// ImageSourceError returns the latest source loading error.
func (v *ImageView) ImageSourceError() error {
	if v == nil {
		return nil
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.sourceErr
}

// IsLoadingImage reports whether a display-sized source request is active.
func (v *ImageView) IsLoadingImage() bool {
	if v == nil {
		return false
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.loading
}

// HasImageSource reports whether an asynchronous source is configured.
func (v *ImageView) HasImageSource() bool {
	if v == nil {
		return false
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.source != nil
}

// SetImageResource loads a drawable by name from the context resources. It
// returns false when the resource is missing.
func (v *ImageView) SetImageResource(name string) bool {
	if v == nil || v.View == nil {
		return false
	}
	res := v.Resources()
	if res == nil {
		return false
	}
	image, ok := res.Image(name)
	if !ok {
		return false
	}
	v.SetImage(image)
	return true
}

// Image returns the current bitmap, or nil.
func (v *ImageView) Image() *Image {
	if v == nil {
		return nil
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.image
}

// SetScaleType changes how the bitmap is fitted into the view.
func (v *ImageView) SetScaleType(scale ImageScaleType) *ImageView {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	v.scale = scale
	v.mu.Unlock()
	v.requestStateRefresh(false)
	return v
}

// ScaleType returns the current scale type.
func (v *ImageView) ScaleType() ImageScaleType {
	if v == nil {
		return ImageScaleFit
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.scale
}

// MeasureContent implements Measurer.
func (v *ImageView) MeasureContent(_ *View, _ Canvas, _ MeasureSpec, _ MeasureSpec) Size {
	if v == nil {
		return Size{}
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.image == nil {
		return Size{}
	}
	return Size{Width: float32(v.image.Width), Height: float32(v.image.Height)}
}

// DrawContent implements Drawer.
func (v *ImageView) DrawContent(view *View, c Canvas, bounds Rect) {
	if v == nil || view == nil || c == nil {
		return
	}
	v.requestDisplayImage(bounds)
	v.mu.RLock()
	img := v.image
	scale := v.scale
	v.mu.RUnlock()
	if img == nil {
		return
	}
	iw := float32(img.Width)
	ih := float32(img.Height)
	if iw <= 0 || ih <= 0 || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	dst := bounds
	switch scale {
	case ImageScaleStretch:
		dst = bounds
	case ImageScaleFill:
		scale := max(bounds.Width()/iw, bounds.Height()/ih)
		dst = centeredRect(bounds, iw*scale, ih*scale)
	case ImageScaleCenter:
		dst = centeredRect(bounds, iw, ih)
	default:
		scale := min(bounds.Width()/iw, bounds.Height()/ih)
		dst = centeredRect(bounds, iw*scale, ih*scale)
	}
	p := Paint{Color: RGBA(255, 255, 255, view.effectiveAlpha())}
	c.DrawImage(img, dst, p)
}

func (v *ImageView) requestDisplayImage(bounds Rect) {
	if v == nil || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	if v.ctx == nil {
		v.mu.Lock()
		v.loading = false
		v.sourceErr = fmt.Errorf("view: image context is unavailable")
		v.mu.Unlock()
		return
	}
	density := v.Density()
	if density <= 0 {
		density = 1
	}
	width := max(int(math.Ceil(float64(bounds.Width()*density))), 1)
	height := max(int(math.Ceil(float64(bounds.Height()*density))), 1)
	v.mu.Lock()
	if v.source == nil {
		v.mu.Unlock()
		return
	}
	if v.image != nil && v.requestWidth == width && v.requestHeight == height {
		v.mu.Unlock()
		return
	}
	if v.sourceErr != nil && v.requestWidth == width && v.requestHeight == height {
		v.mu.Unlock()
		return
	}
	if v.loading && v.requestWidth == width && v.requestHeight == height {
		v.mu.Unlock()
		return
	}
	v.requestWidth = width
	v.requestHeight = height
	v.requestGeneration++
	generation := v.requestGeneration
	oldCancel := v.requestCancel
	requestContext, cancel := context.WithCancel(v.ctx)
	v.requestCancel = cancel
	v.loading = true
	loader := v.loader
	if loader == nil {
		loader = DefaultImageLoader
	}
	source := v.source
	v.mu.Unlock()
	if oldCancel != nil {
		oldCancel()
	}
	loader.Load(requestContext, source, width, height, func(image *Image, err error) {
		if requestContext.Err() != nil {
			return
		}
		v.mu.Lock()
		if generation != v.requestGeneration {
			v.mu.Unlock()
			return
		}
		v.loading = false
		v.sourceErr = err
		if err == nil && image != nil {
			v.image = image
		}
		onLoaded := v.onSourceLoaded
		onFailed := v.onSourceLoadFailed
		layout := v.measuredW <= 0 || v.measuredH <= 0 ||
			(!v.lp.WidthLength.isSet() && v.lp.Width == WrapContent) ||
			(!v.lp.HeightLength.isSet() && v.lp.Height == WrapContent)
		v.mu.Unlock()
		cancel()
		if err == nil && image != nil {
			if onLoaded != nil {
				onLoaded(v, image)
			}
		} else if onFailed != nil {
			onFailed(v, err)
		}
		v.requestStateRefresh(layout)
	})
}

// OnDetachedFromWindow cancels an in-flight image request.
func (v *ImageView) OnDetachedFromWindow(*View) {
	if v == nil {
		return
	}
	v.mu.Lock()
	cancel := v.requestCancel
	v.requestCancel = nil
	v.requestGeneration++
	v.loading = false
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// OnVisibilityChanged invalidates stale source callbacks when the image is
// hidden, then starts a display-sized request again when it becomes visible.
func (v *ImageView) OnVisibilityChanged(*View) {
	if v == nil {
		return
	}
	shown := v.IsShown()
	v.mu.Lock()
	v.requestGeneration++
	v.loading = false
	var cancel context.CancelFunc
	if !shown {
		cancel = v.requestCancel
		v.requestCancel = nil
	}
	v.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if shown {
		v.requestStateRefresh(false)
	}
}

func centeredRect(bounds Rect, width, height float32) Rect {
	left := bounds.Left + (bounds.Width()-width)/2
	top := bounds.Top + (bounds.Height()-height)/2
	return Rect{Left: left, Top: top, Right: left + width, Bottom: top + height}
}
