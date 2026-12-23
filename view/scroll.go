package view

import (
	"math"
	"time"
)

// ScrollAxes selects the directions accepted by a ScrollRegion.
type ScrollAxes uint8

const (
	// ScrollAxisVertical enables vertical scrolling.
	ScrollAxisVertical ScrollAxes = 1 << iota
	// ScrollAxisHorizontal enables horizontal scrolling.
	ScrollAxisHorizontal
	// ScrollAxisBoth enables both directions.
	ScrollAxisBoth = ScrollAxisVertical | ScrollAxisHorizontal
)

func (a ScrollAxes) vertical() bool   { return a&ScrollAxisVertical != 0 }
func (a ScrollAxes) horizontal() bool { return a&ScrollAxisHorizontal != 0 }

// ScrollMetrics is a consistent snapshot of viewport, content and offsets.
type ScrollMetrics struct {
	Offset    Point
	Viewport  Size
	Content   Size
	MaxOffset Point
}

// ScrollPhysics controls fling deceleration and snapping. Zero values select
// stable defaults; Inertia stays disabled until explicitly enabled.
type ScrollPhysics struct {
	Inertia          bool
	Deceleration     float32
	MinFlingVelocity float32
	MaxFlingVelocity float32
	SettleDuration   time.Duration
	SnapInterval     float32
	SnapPointsX      []float32
	SnapPointsY      []float32
}

func (p ScrollPhysics) normalized() ScrollPhysics {
	if p.Deceleration <= 0 {
		p.Deceleration = 5
	}
	if p.MinFlingVelocity <= 0 {
		p.MinFlingVelocity = 80
	}
	if p.MaxFlingVelocity <= 0 {
		p.MaxFlingVelocity = 6000
	}
	if p.MaxFlingVelocity < p.MinFlingVelocity {
		p.MaxFlingVelocity = p.MinFlingVelocity
	}
	if p.SettleDuration <= 0 {
		p.SettleDuration = 520 * time.Millisecond
	}
	p.SnapPointsX = append([]float32(nil), p.SnapPointsX...)
	p.SnapPointsY = append([]float32(nil), p.SnapPointsY...)
	return p
}

// ScrollRegion owns bounded two-axis scrolling state, keyboard movement,
// settling and snap behavior. Widgets decide how content is measured, laid
// out and painted, then share this state instead of duplicating range logic.
type ScrollRegion struct {
	axes      ScrollAxes
	step      float32
	physics   ScrollPhysics
	offset    Point
	viewport  Size
	content   Size
	animation *AnimationHandle
	onChanged func(ScrollMetrics)
}

// NewScrollRegion creates a vertically scrollable region with a 48 DIP step.
func NewScrollRegion() *ScrollRegion {
	return &ScrollRegion{
		axes:    ScrollAxisVertical,
		step:    48,
		physics: ScrollPhysics{}.normalized(),
	}
}

// SetAxes changes accepted scroll directions and clamps disabled offsets.
func (r *ScrollRegion) SetAxes(axes ScrollAxes) *ScrollRegion {
	if r == nil {
		return nil
	}
	r.StopAnimation()
	r.axes = axes
	r.clampOffset()
	return r
}

// Axes returns the enabled scroll directions.
func (r *ScrollRegion) Axes() ScrollAxes {
	if r == nil {
		return 0
	}
	return r.axes
}

// SetStep sets one wheel notch or arrow-key step in DIPs.
func (r *ScrollRegion) SetStep(step float32) *ScrollRegion {
	if r != nil && step > 0 {
		r.step = step
	}
	return r
}

// SetPhysics replaces deceleration and snap configuration.
func (r *ScrollRegion) SetPhysics(physics ScrollPhysics) *ScrollRegion {
	if r == nil {
		return nil
	}
	r.physics = physics.normalized()
	r.StopAnimation()
	return r
}

// Physics returns a copied scroll-physics configuration.
func (r *ScrollRegion) Physics() ScrollPhysics {
	if r == nil {
		return ScrollPhysics{}
	}
	physics := r.physics
	physics.SnapPointsX = append([]float32(nil), physics.SnapPointsX...)
	physics.SnapPointsY = append([]float32(nil), physics.SnapPointsY...)
	return physics
}

// SetOnChanged installs a callback invoked after the retained offset changes.
func (r *ScrollRegion) SetOnChanged(callback func(ScrollMetrics)) *ScrollRegion {
	if r != nil {
		r.onChanged = callback
	}
	return r
}

// Update replaces viewport/content metrics and clamps the current offset.
func (r *ScrollRegion) Update(viewport, content Size) bool {
	if r == nil {
		return false
	}
	r.viewport = Size{Width: max(viewport.Width, 0), Height: max(viewport.Height, 0)}
	r.content = Size{Width: max(content.Width, 0), Height: max(content.Height, 0)}
	return r.clampOffset()
}

// UpdatePreservingAnchor replaces viewport/content metrics while keeping a
// caller-selected content point at the same viewport position on the selected
// axes. It is used when content prepends or grows above the current offset.
func (r *ScrollRegion) UpdatePreservingAnchor(
	viewport, content Size,
	contentAnchor, viewportAnchor Point,
	axes ScrollAxes,
) bool {
	if r == nil {
		return false
	}
	target := r.Offset()
	if axes.horizontal() {
		target.X = contentAnchor.X - viewportAnchor.X
	}
	if axes.vertical() {
		target.Y = contentAnchor.Y - viewportAnchor.Y
	}
	r.viewport = Size{
		Width: max(viewport.Width, 0), Height: max(viewport.Height, 0),
	}
	r.content = Size{
		Width: max(content.Width, 0), Height: max(content.Height, 0),
	}
	return r.setOffset(target.X, target.Y)
}

// Metrics returns the current normalized viewport, content and offset.
func (r *ScrollRegion) Metrics() ScrollMetrics {
	if r == nil {
		return ScrollMetrics{}
	}
	r.clampOffset()
	maxOffset := r.maxOffset()
	return ScrollMetrics{
		Offset:    r.offset,
		Viewport:  r.viewport,
		Content:   r.content,
		MaxOffset: maxOffset,
	}
}

// Offset returns the clamped horizontal and vertical offsets.
func (r *ScrollRegion) Offset() Point {
	if r == nil {
		return Point{}
	}
	return r.Metrics().Offset
}

// ScrollTo moves to an absolute content position, clamped to current bounds.
func (r *ScrollRegion) ScrollTo(x, y float32) bool {
	if r == nil {
		return false
	}
	r.StopAnimation()
	return r.setOffset(x, y)
}

// ScrollBy moves relative to the current offset and returns actual consumption.
func (r *ScrollRegion) ScrollBy(dx, dy float32) (consumedX, consumedY float32) {
	if r == nil {
		return 0, 0
	}
	before := r.Metrics().Offset
	r.StopAnimation()
	r.setOffset(before.X+dx, before.Y+dy)
	after := r.Offset()
	return after.X - before.X, after.Y - before.Y
}

// Consume applies a scroll delta and reports the portion accepted by this
// region. Callers can forward the remainder to a parent nested scroll host.
func (r *ScrollRegion) Consume(dx, dy float32) (consumedX, consumedY float32) {
	return r.ScrollBy(dx, dy)
}

// HandleWheel consumes a wheel event using configured axes and step.
func (r *ScrollRegion) HandleWheel(event *Event) bool {
	if r == nil || event == nil {
		return false
	}
	dx, dy := r.wheelDelta(event)
	consumedX, consumedY := r.Consume(dx, dy)
	return consumedX != 0 || consumedY != 0
}

func (r *ScrollRegion) wheelDelta(event *Event) (float32, float32) {
	if r == nil || event == nil {
		return 0, 0
	}
	dx, dy := float32(0), float32(0)
	if r.axes.horizontal() {
		dx = event.DeltaX * r.step
	}
	if r.axes.vertical() {
		dy = event.DeltaY * r.step
	}
	return dx, dy
}

// HandleKey applies common navigation keys and reports whether the event was
// consumed. Home and End act on the primary axis: vertical when enabled,
// otherwise horizontal.
func (r *ScrollRegion) HandleKey(event *Event) bool {
	if r == nil || event == nil {
		return false
	}
	metrics := r.Metrics()
	vertical := r.axes.vertical()
	horizontal := r.axes.horizontal()
	if !vertical && !horizontal {
		return false
	}
	var dx, dy float32
	switch event.Key {
	case KeyLeft:
		if !horizontal {
			return false
		}
		dx = -r.step
	case KeyRight:
		if !horizontal {
			return false
		}
		dx = r.step
	case KeyUp:
		if !vertical {
			return false
		}
		dy = -r.step
	case KeyDown:
		if !vertical {
			return false
		}
		dy = r.step
	case KeyPageUp:
		if vertical {
			dy = -metrics.Viewport.Height * 0.8
		} else {
			dx = -metrics.Viewport.Width * 0.8
		}
	case KeyPageDown:
		if vertical {
			dy = metrics.Viewport.Height * 0.8
		} else {
			dx = metrics.Viewport.Width * 0.8
		}
	case KeyHome:
		if vertical {
			r.ScrollTo(metrics.Offset.X, 0)
		} else {
			r.ScrollTo(0, metrics.Offset.Y)
		}
		return true
	case KeyEnd:
		if vertical {
			r.ScrollTo(metrics.Offset.X, metrics.MaxOffset.Y)
		} else {
			r.ScrollTo(metrics.MaxOffset.X, metrics.Offset.Y)
		}
		return true
	default:
		return false
	}
	consumedX, consumedY := r.ScrollBy(dx, dy)
	return consumedX != 0 || consumedY != 0
}

// SmoothScrollTo animates to an absolute offset and settles on snap points
// when configured. The final value is committed immediately when display
// frames are unavailable.
func (r *ScrollRegion) SmoothScrollTo(view *View, x, y float32) bool {
	if r == nil {
		return false
	}
	r.StopAnimation()
	target := r.clampPoint(x, y)
	start := r.Offset()
	if target == start {
		return false
	}
	duration := r.physics.SettleDuration
	r.animation = AnimateFrames(view, duration, func(progress float32) {
		r.setOffset(
			start.X+(target.X-start.X)*progress,
			start.Y+(target.Y-start.Y)*progress,
		)
	}, func() {
		r.setOffset(target.X, target.Y)
		r.animation = nil
		r.snap()
	})
	return true
}

// Fling applies velocity in DIPs per second, decelerates to a bounded target,
// then snaps when snap points are configured.
func (r *ScrollRegion) Fling(view *View, velocityX, velocityY float32) bool {
	if r == nil {
		return false
	}
	r.StopAnimation()
	physics := r.physics.normalized()
	velocityX = finiteFloat(velocityX)
	velocityY = finiteFloat(velocityY)
	if !r.axes.horizontal() || r.maxOffset().X <= 0 {
		velocityX = 0
	}
	if !r.axes.vertical() || r.maxOffset().Y <= 0 {
		velocityY = 0
	}
	speed := max(absf(velocityX), absf(velocityY))
	if !physics.Inertia || speed < physics.MinFlingVelocity {
		return r.snap()
	}
	velocityX = clampFloat(velocityX, -physics.MaxFlingVelocity, physics.MaxFlingVelocity)
	velocityY = clampFloat(velocityY, -physics.MaxFlingVelocity, physics.MaxFlingVelocity)
	start := r.Offset()
	target := r.clampPoint(
		start.X+velocityX/physics.Deceleration,
		start.Y+velocityY/physics.Deceleration,
	)
	if target == start {
		return r.snap()
	}
	duration := physics.SettleDuration
	decay := float64(physics.Deceleration) * duration.Seconds()
	normalizer := 1 - math.Exp(-decay)
	r.animation = AnimateFrames(view, duration, func(progress float32) {
		timeProgress := float64(progress) * duration.Seconds()
		motion := float32((1 - math.Exp(-float64(physics.Deceleration)*timeProgress)) / normalizer)
		r.setOffset(
			start.X+(target.X-start.X)*motion,
			start.Y+(target.Y-start.Y)*motion,
		)
	}, func() {
		r.setOffset(target.X, target.Y)
		r.animation = nil
		r.snap()
	})
	return true
}

// Snap moves each enabled axis to its nearest configured snap point.
func (r *ScrollRegion) Snap() bool {
	return r.snap()
}

// StopAnimation cancels smooth movement and inertia without reverting state.
func (r *ScrollRegion) StopAnimation() {
	if r != nil && r.animation != nil {
		r.animation.Stop()
		r.animation = nil
	}
}

func (r *ScrollRegion) snap() bool {
	if r == nil {
		return false
	}
	r.StopAnimation()
	offset := r.Offset()
	maxOffset := r.maxOffset()
	if r.axes.horizontal() {
		if target, ok := nearestSnapPoint(
			offset.X, maxOffset.X, r.physics.SnapPointsX, r.physics.SnapInterval,
		); ok {
			offset.X = target
		}
	}
	if r.axes.vertical() {
		if target, ok := nearestSnapPoint(
			offset.Y, maxOffset.Y, r.physics.SnapPointsY, r.physics.SnapInterval,
		); ok {
			offset.Y = target
		}
	}
	return r.setOffset(offset.X, offset.Y)
}

func nearestSnapPoint(
	current, maximum float32,
	points []float32, interval float32,
) (float32, bool) {
	best, found := current, false
	consider := func(candidate float32) {
		candidate = clampFloat(candidate, 0, maximum)
		if !found || absf(candidate-current) < absf(best-current) {
			best, found = candidate, true
		}
	}
	if len(points) > 0 {
		consider(0)
		consider(maximum)
	}
	for _, point := range points {
		consider(point)
	}
	if interval > 0 {
		consider(0)
		for point := interval; point < maximum; point += interval {
			consider(point)
		}
		consider(maximum)
	}
	if !found || best == current {
		return current, false
	}
	return best, true
}

func (r *ScrollRegion) setOffset(x, y float32) bool {
	next := r.clampPoint(x, y)
	if next == r.offset {
		return false
	}
	r.offset = next
	if r.onChanged != nil {
		r.onChanged(r.Metrics())
	}
	return true
}

func (r *ScrollRegion) clampOffset() bool {
	return r.setOffset(r.offset.X, r.offset.Y)
}

func (r *ScrollRegion) clampPoint(x, y float32) Point {
	maxOffset := r.maxOffset()
	if !r.axes.horizontal() {
		x = 0
	}
	if !r.axes.vertical() {
		y = 0
	}
	return Point{
		X: clampFloat(finiteFloat(x), 0, maxOffset.X),
		Y: clampFloat(finiteFloat(y), 0, maxOffset.Y),
	}
}

func (r *ScrollRegion) maxOffset() Point {
	if r == nil {
		return Point{}
	}
	return Point{
		X: max(r.content.Width-r.viewport.Width, 0),
		Y: max(r.content.Height-r.viewport.Height, 0),
	}
}

func finiteFloat(value float32) float32 {
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return 0
	}
	return value
}
