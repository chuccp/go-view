package view

import "math"

// Filter describes one ordered color and blur operation. Adjustment fields use
// zero as identity: Brightness, Contrast, and Saturation are offsets in
// -1..1; Grayscale and Sepia are range 0..1; Blur is in DIPs.
type Filter struct {
	Blur       float32
	Brightness float32
	Contrast   float32
	Saturation float32
	Grayscale  float32
	Sepia      float32
	HueRotate  float32
}

// IsIdentity reports whether applying the filter would not change pixels.
func (f Filter) IsIdentity() bool {
	f = f.Normalize()
	return f.Blur == 0 && f.Brightness == 0 && f.Contrast == 0 &&
		f.Saturation == 0 && f.Grayscale == 0 && f.Sepia == 0 && f.HueRotate == 0
}

// Normalize clamps ranges and removes non-finite values.
func (f Filter) Normalize() Filter {
	finite := func(value float32) float32 {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0
		}
		return value
	}
	f.Blur = max(0, finite(f.Blur))
	f.Brightness = clampFloat(finite(f.Brightness), -1, 1)
	f.Contrast = clampFloat(finite(f.Contrast), -1, 1)
	f.Saturation = clampFloat(finite(f.Saturation), -1, 1)
	f.Grayscale = clampFloat(finite(f.Grayscale), 0, 1)
	f.Sepia = clampFloat(finite(f.Sepia), 0, 1)
	f.HueRotate = finite(f.HueRotate)
	return f
}

// FilterCanvas is an optional compositor capability that renders a View into
// an isolated result and applies content filters before compositing it back.
type FilterCanvas interface {
	Canvas
	BeginFilter(bounds Rect, filters []Filter)
	EndFilter()
}

// BackdropFilterCanvas is an optional compositor capability that filters the
// pixels already present behind a View.
type BackdropFilterCanvas interface {
	Canvas
	BackdropFilter(bounds Rect, filters []Filter)
}

// SetFilters replaces the filters applied to this View's complete rendered
// result, including background and descendants.
func (v *View) SetFilters(filters ...Filter) *View {
	if v == nil {
		return nil
	}
	target := make([]Filter, 0, len(filters))
	for _, filter := range filters {
		filter = filter.Normalize()
		if !filter.IsIdentity() {
			target = append(target, filter)
		}
	}
	if len(target) == len(v.contentFilters) &&
		v.startAutoSurfaceTransition(autoSurfaceChanges{
			contentFilters: true,
			value:          autoSurfaceTarget{contentFilters: target},
		}) {
		return v
	}
	v.contentFilters = append(v.contentFilters[:0], target...)
	v.RequestComposition()
	return v
}

// SetBackdropFilters replaces filters applied to pixels already composited
// behind this View. Multiple filters run in declaration order.
func (v *View) SetBackdropFilters(filters ...Filter) *View {
	if v == nil {
		return nil
	}
	target := make([]Filter, 0, len(filters))
	for _, filter := range filters {
		filter = filter.Normalize()
		if !filter.IsIdentity() {
			target = append(target, filter)
		}
	}
	if len(target) == len(v.backdropFilters) &&
		v.startAutoSurfaceTransition(autoSurfaceChanges{
			backdropFilters: true,
			value:           autoSurfaceTarget{backdropFilters: target},
		}) {
		return v
	}
	v.backdropFilters = append(v.backdropFilters[:0], target...)
	// Backdrop sampling is recorded in the local command list, so a new
	// composition alone would retain stale commands.
	v.Invalidate()
	return v
}

func (v *View) drawBackdropFilters(canvas Canvas, bounds Rect) {
	filters := v.resolvedBackdropFilters()
	if v == nil || canvas == nil || len(filters) == 0 {
		return
	}
	canvas.Save()
	radii := v.resolvedCornerRadii()
	if maxRadius(radii) > 0 {
		ClipRoundRectRadii(canvas, bounds, radii)
	} else {
		canvas.ClipRect(bounds)
	}
	ApplyBackdropFilters(canvas, bounds, filters)
	canvas.Restore()
}

// SupportsContentFilters reports whether this Canvas can isolate and filter a
// View result.
func SupportsContentFilters(canvas Canvas) bool {
	_, ok := canvas.(FilterCanvas)
	return ok
}

// SupportsBackdropFilters reports whether this Canvas can sample and filter
// already composed pixels.
func SupportsBackdropFilters(canvas Canvas) bool {
	_, ok := canvas.(BackdropFilterCanvas)
	return ok
}

// ApplyBackdropFilters records or applies background filters for bounds.
func ApplyBackdropFilters(canvas Canvas, bounds Rect, filters []Filter) {
	if canvas == nil || len(filters) == 0 {
		return
	}
	if native, ok := canvas.(BackdropFilterCanvas); ok {
		native.BackdropFilter(bounds, append([]Filter(nil), filters...))
	}
}

func cloneFilters(filters []Filter) []Filter {
	return append([]Filter(nil), filters...)
}

func expandContentFilterBounds(bounds Rect, filters []Filter) Rect {
	radius := float32(0)
	for _, filter := range filters {
		if filter.Blur > 0 {
			// Three box passes are used by the software reference. Include the
			// complete support radius so blurred edges are not clipped.
			radius += filter.Blur * 3
		}
	}
	return bounds.Inflate(radius)
}
