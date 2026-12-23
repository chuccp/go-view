package view

import "math"

// IdentityMatrix returns the identity transform.
func IdentityMatrix() Matrix {
	return Matrix{A: 1, D: 1}
}

// TranslationMatrix returns a translation transform.
func TranslationMatrix(dx, dy float32) Matrix {
	return Matrix{A: 1, D: 1, E: dx, F: dy}
}

// ScaleMatrix returns a scale transform around the local origin.
func ScaleMatrix(sx, sy float32) Matrix {
	return Matrix{A: sx, D: sy}
}

// RotationMatrix returns a clockwise-on-screen rotation in degrees.
func RotationMatrix(degrees float32) Matrix {
	radians := float64(degrees) * math.Pi / 180
	c, s := float32(math.Cos(radians)), float32(math.Sin(radians))
	return Matrix{A: c, B: s, C: -s, D: c}
}

// IsIdentity reports whether m is exactly the identity transform.
func (m Matrix) IsIdentity() bool {
	return m == IdentityMatrix()
}

// Multiply returns the transform that applies m first and next second.
func (m Matrix) Multiply(next Matrix) Matrix {
	return Matrix{
		A: m.A*next.A + m.C*next.B,
		B: m.B*next.A + m.D*next.B,
		C: m.A*next.C + m.C*next.D,
		D: m.B*next.C + m.D*next.D,
		E: m.A*next.E + m.C*next.F + m.E,
		F: m.B*next.E + m.D*next.F + m.F,
	}
}

// TransformPoint applies m to one point.
func (m Matrix) TransformPoint(x, y float32) (float32, float32) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// TransformRect returns the axis-aligned bounds of the transformed rectangle.
func (m Matrix) TransformRect(r Rect) Rect {
	x0, y0 := m.TransformPoint(r.Left, r.Top)
	x1, y1 := m.TransformPoint(r.Right, r.Top)
	x2, y2 := m.TransformPoint(r.Right, r.Bottom)
	x3, y3 := m.TransformPoint(r.Left, r.Bottom)
	return Rect{
		Left:   min(min(x0, x1), min(x2, x3)),
		Top:    min(min(y0, y1), min(y2, y3)),
		Right:  max(max(x0, x1), max(x2, x3)),
		Bottom: max(max(y0, y1), max(y2, y3)),
	}
}

// Invert returns the inverse transform.
func (m Matrix) Invert() (Matrix, bool) {
	det := m.A*m.D - m.B*m.C
	if absf(det) < 1e-6 {
		return Matrix{}, false
	}
	inv := 1 / det
	return Matrix{
		A: m.D * inv,
		B: -m.B * inv,
		C: -m.C * inv,
		D: m.A * inv,
		E: (m.C*m.F - m.D*m.E) * inv,
		F: (m.B*m.E - m.A*m.F) * inv,
	}, true
}

// ViewTransform is the Android-style visual transform for one View. It never
// changes measure or layout bounds. Transform origin coordinates are normalized
// to the View's measured rectangle: (0,0) is top-left and (1,1) is bottom-right.
type ViewTransform struct {
	TranslationX     float32
	TranslationY     float32
	ScaleX           float32
	ScaleY           float32
	Rotation         float32
	SkewX            float32
	SkewY            float32
	RotateX          float32
	RotateY          float32
	Perspective      float32
	TransformOriginX float32
	TransformOriginY float32
	Alpha            float32
	Elevation        float32
}

// DefaultViewTransform returns the identity View transform.
func DefaultViewTransform() ViewTransform {
	return ViewTransform{
		ScaleX:           1,
		ScaleY:           1,
		TransformOriginX: 0.5,
		TransformOriginY: 0.5,
		Alpha:            1,
	}
}

func (t ViewTransform) normalized() ViewTransform {
	if t == (ViewTransform{}) {
		return DefaultViewTransform()
	}
	if t.ScaleX == 0 && t.ScaleY == 0 {
		t.ScaleX, t.ScaleY = 1, 1
	} else {
		if t.ScaleX == 0 {
			t.ScaleX = 1
		}
		if t.ScaleY == 0 {
			t.ScaleY = 1
		}
	}
	if t.Alpha < 0 {
		t.Alpha = 0
	} else if t.Alpha > 1 {
		t.Alpha = 1
	}
	if t.SkewX < -89 {
		t.SkewX = -89
	} else if t.SkewX > 89 {
		t.SkewX = 89
	}
	if t.SkewY < -89 {
		t.SkewY = -89
	} else if t.SkewY > 89 {
		t.SkewY = 89
	}
	if t.Perspective < 0 {
		t.Perspective = 0
	}
	t.TransformOriginX = clampUnit(t.TransformOriginX)
	t.TransformOriginY = clampUnit(t.TransformOriginY)
	return t
}

func (t ViewTransform) matrix(width, height float32) Matrix {
	if t.normalized().hasExtendedProjection() {
		return t.projectiveMatrix(width, height).AffineApproximation()
	}
	return t.affineMatrix(width, height)
}

func (v *View) transformSnapshot() ViewTransform {
	if v == nil {
		return DefaultViewTransform()
	}
	return v.transform.normalized()
}

// Transform returns the current View transform.
func (v *View) Transform() ViewTransform {
	return v.transformSnapshot()
}

// SetTransform replaces the complete View transform.
func (v *View) SetTransform(t ViewTransform) *View {
	if v == nil {
		return nil
	}
	t = t.normalized()
	current := v.transformSnapshot()
	if current == t &&
		v.translationX == t.TranslationX &&
		v.translationY == t.TranslationY {
		return v
	}
	if v.autoTransition.Enabled && v.autoTransitionDepth == 0 {
		if v.startAutoTransition(current, t) {
			return v
		}
	}
	if v.autoTransitionDepth == 0 {
		v.clearAutoTransitionTarget()
	}
	v.applyTransform(t)
	return v
}

func (v *View) applyTransform(t ViewTransform) {
	if v == nil {
		return
	}
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	v.translationX, v.translationY = t.TranslationX, t.TranslationY
	v.transform = t
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	v.InvalidateProperties()
}

// SetSkew sets the horizontal and vertical skew angles in degrees.
func (v *View) SetSkew(xDegrees, yDegrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.SkewX, t.SkewY = xDegrees, yDegrees
	return v.SetTransform(t)
}

// SetSkewX sets the horizontal skew angle in degrees.
func (v *View) SetSkewX(degrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.SkewX = degrees
	return v.SetTransform(t)
}

// SetSkewY sets the vertical skew angle in degrees.
func (v *View) SetSkewY(degrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.SkewY = degrees
	return v.SetTransform(t)
}

// SetRotateX sets the 3D rotation around the horizontal axis in degrees.
func (v *View) SetRotateX(degrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.RotateX = degrees
	return v.SetTransform(t)
}

// SetRotateY sets the 3D rotation around the vertical axis in degrees.
func (v *View) SetRotateY(degrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.RotateY = degrees
	return v.SetTransform(t)
}

// SetPerspective sets the perspective camera distance in DIP. Zero disables
// perspective projection.
func (v *View) SetPerspective(distance float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.Perspective = distance
	return v.SetTransform(t)
}

func (v *View) startAutoTransition(
	current, target ViewTransform,
) bool {
	if v == nil || !v.autoTransition.Enabled {
		return false
	}
	surfaceCurrent := v.autoSurfaceSnapshot()
	layoutCurrent := v.autoLayoutSnapshot()
	effective := target
	effectiveSurface := surfaceCurrent
	effectiveLayout := layoutCurrent
	wasPending := v.autoTargetSet
	if wasPending {
		effective = v.autoTarget
		effectiveSurface = v.autoSurfaceTarget
		effectiveLayout = v.autoLayoutTarget
	}
	requested := make(map[Property]bool, 7)
	requestedAny := false
	consider := func(property Property, from, to float32) {
		if from == to {
			return
		}
		requested[property] = true
		requestedAny = true
	}
	consider(PropertyAlpha, current.Alpha, target.Alpha)
	consider(PropertyTranslationX, current.TranslationX, target.TranslationX)
	consider(PropertyTranslationY, current.TranslationY, target.TranslationY)
	consider(PropertyScaleX, current.ScaleX, target.ScaleX)
	consider(PropertyScaleY, current.ScaleY, target.ScaleY)
	consider(PropertyRotation, current.Rotation, target.Rotation)
	consider(PropertyElevation, current.Elevation, target.Elevation)
	consider(PropertySkewX, current.SkewX, target.SkewX)
	consider(PropertySkewY, current.SkewY, target.SkewY)
	consider(PropertyRotateX, current.RotateX, target.RotateX)
	consider(PropertyRotateY, current.RotateY, target.RotateY)
	consider(PropertyPerspective, current.Perspective, target.Perspective)
	if wasPending {
		if requested[PropertyAlpha] {
			effective.Alpha = target.Alpha
		}
		if requested[PropertyTranslationX] {
			effective.TranslationX = target.TranslationX
		}
		if requested[PropertyTranslationY] {
			effective.TranslationY = target.TranslationY
		}
		if requested[PropertyScaleX] {
			effective.ScaleX = target.ScaleX
		}
		if requested[PropertyScaleY] {
			effective.ScaleY = target.ScaleY
		}
		if requested[PropertyRotation] {
			effective.Rotation = target.Rotation
		}
		if requested[PropertyElevation] {
			effective.Elevation = target.Elevation
		}
		if requested[PropertySkewX] {
			effective.SkewX = target.SkewX
		}
		if requested[PropertySkewY] {
			effective.SkewY = target.SkewY
		}
		if requested[PropertyRotateX] {
			effective.RotateX = target.RotateX
		}
		if requested[PropertyRotateY] {
			effective.RotateY = target.RotateY
		}
		if requested[PropertyPerspective] {
			effective.Perspective = target.Perspective
		}
	}
	effective.TransformOriginX = target.TransformOriginX
	effective.TransformOriginY = target.TransformOriginY
	if !requestedAny && effective == current &&
		autoSurfaceEqual(effectiveSurface, surfaceCurrent) &&
		effectiveLayout == layoutCurrent {
		return false
	}
	pivot := current
	pivot.TransformOriginX = target.TransformOriginX
	pivot.TransformOriginY = target.TransformOriginY
	if pivot != current {
		v.applyTransform(pivot)
	}
	v.autoTarget = effective
	v.autoSurfaceTarget = effectiveSurface
	v.autoLayoutTarget = effectiveLayout
	v.autoTargetSet = true
	tracks := v.autoTransitionTracks(
		current, surfaceCurrent, layoutCurrent,
		effective, effectiveSurface, effectiveLayout,
	)
	if len(tracks) == 0 {
		v.clearAutoTransitionTarget()
		return true
	}
	v.startAutoTransitionTracks(tracks)
	return true
}

type autoSurfaceTarget struct {
	background      Color
	borderColor     Color
	borderWidth     float32
	textColor       Color
	radius          float32
	contentFilters  []Filter
	backdropFilters []Filter
	shadows         []Shadow
}

type autoSurfaceChanges struct {
	background      bool
	borderColor     bool
	borderWidth     bool
	textColor       bool
	radius          bool
	contentFilters  bool
	backdropFilters bool
	shadows         bool
	value           autoSurfaceTarget
}

type autoLayoutTarget struct {
	width, height float32
	margins       Insets
	padding       Insets
}

type autoLayoutChanges struct {
	width, height bool
	margins       bool
	padding       bool
	value         autoLayoutTarget
}

func (v *View) autoSurfaceSnapshot() autoSurfaceTarget {
	if v == nil {
		return autoSurfaceTarget{}
	}
	return autoSurfaceTarget{
		background: v.bg, borderColor: v.borderColor,
		borderWidth: v.borderWidth, textColor: v.textColor,
		radius:          v.radius,
		contentFilters:  append([]Filter(nil), v.contentFilters...),
		backdropFilters: append([]Filter(nil), v.backdropFilters...),
		shadows:         append([]Shadow(nil), v.shadows...),
	}
}

func (v *View) autoLayoutSnapshot() autoLayoutTarget {
	if v == nil {
		return autoLayoutTarget{}
	}
	return autoLayoutTarget{
		width: v.lp.Width, height: v.lp.Height,
		margins: v.lp.Margins, padding: v.padding,
	}
}

func autoLayoutInsetsFinite(insets Insets) bool {
	return finiteFloat(insets.Left) == insets.Left &&
		finiteFloat(insets.Top) == insets.Top &&
		finiteFloat(insets.Right) == insets.Right &&
		finiteFloat(insets.Bottom) == insets.Bottom
}

func (v *View) noteLayoutAnimation() {
	if v == nil {
		return
	}
	if root := v.uiRoot.Load(); root != nil {
		root.noteLayoutAnimation()
	}
}

func (v *View) startAutoLayoutTransition(changes autoLayoutChanges) bool {
	if v == nil || !v.autoTransition.Enabled ||
		!v.autoTransition.Layout || v.autoTransitionDepth != 0 {
		return false
	}
	currentTransform := v.transformSnapshot()
	currentSurface := v.autoSurfaceSnapshot()
	currentLayout := v.autoLayoutSnapshot()
	effectiveTransform := currentTransform
	effectiveSurface := currentSurface
	effectiveLayout := currentLayout
	wasPending := v.autoTargetSet
	if wasPending {
		effectiveTransform = v.autoTarget
		effectiveSurface = v.autoSurfaceTarget
		effectiveLayout = v.autoLayoutTarget
	}
	if changes.width {
		effectiveLayout.width = changes.value.width
	}
	if changes.height {
		effectiveLayout.height = changes.value.height
	}
	if changes.margins {
		effectiveLayout.margins = changes.value.margins
	}
	if changes.padding {
		effectiveLayout.padding = changes.value.padding
	}
	if !wasPending && effectiveLayout == currentLayout {
		return false
	}
	if changes.width {
		v.lp.WidthLength = Length{}
	}
	if changes.height {
		v.lp.HeightLength = Length{}
	}
	v.autoTarget = effectiveTransform
	v.autoSurfaceTarget = effectiveSurface
	v.autoLayoutTarget = effectiveLayout
	v.autoTargetSet = true
	tracks := v.autoTransitionTracks(
		currentTransform, currentSurface, currentLayout,
		effectiveTransform, effectiveSurface, effectiveLayout,
	)
	if len(tracks) == 0 {
		v.clearAutoTransitionTarget()
		return true
	}
	v.startAutoTransitionTracks(tracks)
	return true
}

func (v *View) startAutoSurfaceTransition(
	changes autoSurfaceChanges,
) bool {
	if v == nil || !v.autoTransition.Enabled ||
		!v.autoTransition.Surface || v.autoTransitionDepth != 0 {
		return false
	}
	currentTransform := v.transformSnapshot()
	currentSurface := v.autoSurfaceSnapshot()
	currentLayout := v.autoLayoutSnapshot()
	effectiveTransform := currentTransform
	effectiveSurface := currentSurface
	effectiveLayout := currentLayout
	wasPending := v.autoTargetSet
	if wasPending {
		effectiveTransform = v.autoTarget
		effectiveSurface = v.autoSurfaceTarget
		effectiveLayout = v.autoLayoutTarget
	}
	if changes.background {
		effectiveSurface.background = changes.value.background
	}
	if changes.borderColor {
		effectiveSurface.borderColor = changes.value.borderColor
	}
	if changes.borderWidth {
		effectiveSurface.borderWidth = max(changes.value.borderWidth, 0)
	}
	if changes.textColor {
		effectiveSurface.textColor = changes.value.textColor
	}
	if changes.radius {
		effectiveSurface.radius = max(changes.value.radius, 0)
	}
	if changes.contentFilters {
		effectiveSurface.contentFilters = append(
			[]Filter(nil), changes.value.contentFilters...,
		)
	}
	if changes.backdropFilters {
		effectiveSurface.backdropFilters = append(
			[]Filter(nil), changes.value.backdropFilters...,
		)
	}
	if changes.shadows {
		effectiveSurface.shadows = append(
			[]Shadow(nil), changes.value.shadows...,
		)
	}
	if !wasPending && autoSurfaceEqual(effectiveSurface, currentSurface) &&
		effectiveLayout == currentLayout {
		return false
	}
	if changes.background {
		v.bgSet = true
	}
	if changes.borderColor || changes.borderWidth {
		v.borderSet = true
	}
	if changes.radius {
		v.radiusSet = true
	}
	v.autoTarget = effectiveTransform
	v.autoSurfaceTarget = effectiveSurface
	v.autoLayoutTarget = effectiveLayout
	v.autoTargetSet = true
	tracks := v.autoTransitionTracks(
		currentTransform, currentSurface,
		currentLayout, effectiveTransform, effectiveSurface, effectiveLayout,
	)
	if len(tracks) == 0 {
		v.clearAutoTransitionTarget()
		return true
	}
	v.startAutoTransitionTracks(tracks)
	return true
}

func (v *View) autoTransitionTracks(
	current ViewTransform,
	currentSurface autoSurfaceTarget,
	currentLayout autoLayoutTarget,
	target ViewTransform,
	targetSurface autoSurfaceTarget,
	targetLayout autoLayoutTarget,
) []*propertyTrack {
	duration := v.autoTransition.Duration
	if duration <= 0 {
		duration = v.Theme().Motion.Medium
	}
	tracks := make([]*propertyTrack, 0, 21)
	addTransform := func(property Property, from, to float32) {
		if from == to {
			return
		}
		tracks = append(tracks, &propertyTrack{
			target: v, property: property,
			from: from, to: to,
			duration: duration, startDelay: v.autoTransition.StartDelay,
			fillMode:     AnimationFillForwards,
			interpolator: v.autoTransition.Interpolator,
		})
	}
	addTransform(PropertyAlpha, current.Alpha, target.Alpha)
	addTransform(PropertyTranslationX, current.TranslationX, target.TranslationX)
	addTransform(PropertyTranslationY, current.TranslationY, target.TranslationY)
	addTransform(PropertyScaleX, current.ScaleX, target.ScaleX)
	addTransform(PropertyScaleY, current.ScaleY, target.ScaleY)
	addTransform(PropertyRotation, current.Rotation, target.Rotation)
	addTransform(PropertyElevation, current.Elevation, target.Elevation)
	addTransform(PropertySkewX, current.SkewX, target.SkewX)
	addTransform(PropertySkewY, current.SkewY, target.SkewY)
	addTransform(PropertyRotateX, current.RotateX, target.RotateX)
	addTransform(PropertyRotateY, current.RotateY, target.RotateY)
	addTransform(PropertyPerspective, current.Perspective, target.Perspective)

	addSurface := func(
		from, to float32,
		apply func(*View, float32),
	) {
		if from == to {
			return
		}
		tracks = append(tracks, &propertyTrack{
			target: v, apply: apply, from: from, to: to,
			duration: duration, startDelay: v.autoTransition.StartDelay,
			fillMode:     AnimationFillForwards,
			interpolator: v.autoTransition.Interpolator,
		})
	}
	v.appendAutoColorTracks(
		addSurface,
		currentSurface.background, targetSurface.background,
		func(target *View) Color { return target.bg },
		func(target *View, color Color) {
			target.bg = color
			target.Invalidate()
		},
	)
	v.appendAutoColorTracks(
		addSurface,
		currentSurface.borderColor, targetSurface.borderColor,
		func(target *View) Color { return target.borderColor },
		func(target *View, color Color) {
			target.borderColor = color
			target.Invalidate()
		},
	)
	addSurface(
		currentSurface.borderWidth, targetSurface.borderWidth,
		func(target *View, value float32) {
			target.borderWidth = max(value, 0)
			target.Invalidate()
		},
	)
	v.appendAutoColorTracks(
		addSurface,
		currentSurface.textColor, targetSurface.textColor,
		func(target *View) Color { return target.textColor },
		func(target *View, color Color) {
			target.textColor = color
			target.commitFlags.Or(uint32(commitStyleSubtreeChanged))
			target.Invalidate()
		},
	)
	addSurface(
		currentSurface.radius, targetSurface.radius,
		func(target *View, value float32) {
			target.radius = max(value, 0)
			target.Invalidate()
		},
	)
	v.appendAutoFilterTracks(
		addSurface,
		currentSurface.contentFilters,
		targetSurface.contentFilters,
		func(target *View) []Filter { return target.contentFilters },
		func(target *View, filters []Filter) {
			target.contentFilters = append(target.contentFilters[:0], filters...)
			target.RequestComposition()
		},
	)
	v.appendAutoFilterTracks(
		addSurface,
		currentSurface.backdropFilters,
		targetSurface.backdropFilters,
		func(target *View) []Filter { return target.backdropFilters },
		func(target *View, filters []Filter) {
			target.backdropFilters = append(target.backdropFilters[:0], filters...)
			target.Invalidate()
		},
	)
	v.appendAutoShadowTracks(
		addSurface,
		currentSurface.shadows,
		targetSurface.shadows,
		func(target *View) []Shadow { return target.shadows },
		func(target *View, shadows []Shadow) {
			target.shadows = append(target.shadows[:0], shadows...)
			target.Invalidate()
		},
	)
	if v.autoTransition.Layout {
		addLayout := func(
			from, to float32,
			apply func(*View, float32),
		) {
			if from == to {
				return
			}
			tracks = append(tracks, &propertyTrack{
				target: v, apply: func(target *View, value float32) {
					apply(target, value)
					target.RequestLayout()
					target.noteLayoutAnimation()
				},
				from: from, to: to,
				duration: duration, startDelay: v.autoTransition.StartDelay,
				fillMode:     AnimationFillForwards,
				interpolator: v.autoTransition.Interpolator,
			})
		}
		addLayout(currentLayout.width, targetLayout.width,
			func(target *View, value float32) {
				target.lp.Width = max(value, 0)
				target.lp.WidthLength = Length{}
			})
		addLayout(currentLayout.height, targetLayout.height,
			func(target *View, value float32) {
				target.lp.Height = max(value, 0)
				target.lp.HeightLength = Length{}
			})
		addLayout(currentLayout.margins.Left, targetLayout.margins.Left,
			func(target *View, value float32) {
				target.lp.Margins.Left = value
			})
		addLayout(currentLayout.margins.Top, targetLayout.margins.Top,
			func(target *View, value float32) {
				target.lp.Margins.Top = value
			})
		addLayout(currentLayout.margins.Right, targetLayout.margins.Right,
			func(target *View, value float32) {
				target.lp.Margins.Right = value
			})
		addLayout(currentLayout.margins.Bottom, targetLayout.margins.Bottom,
			func(target *View, value float32) {
				target.lp.Margins.Bottom = value
			})
		addLayout(currentLayout.padding.Left, targetLayout.padding.Left,
			func(target *View, value float32) {
				target.padding.Left = value
			})
		addLayout(currentLayout.padding.Top, targetLayout.padding.Top,
			func(target *View, value float32) {
				target.padding.Top = value
			})
		addLayout(currentLayout.padding.Right, targetLayout.padding.Right,
			func(target *View, value float32) {
				target.padding.Right = value
			})
		addLayout(currentLayout.padding.Bottom, targetLayout.padding.Bottom,
			func(target *View, value float32) {
				target.padding.Bottom = value
			})
	}
	return tracks
}

func (v *View) appendAutoColorTracks(
	add func(float32, float32, func(*View, float32)),
	from, to Color,
	get func(*View) Color,
	applyColor func(*View, Color),
) {
	addColorComponent := func(index int) {
		componentOf := func(color Color) uint8 {
			switch index {
			case 0:
				return color.R
			case 1:
				return color.G
			case 2:
				return color.B
			default:
				return color.A
			}
		}
		add(float32(componentOf(from)), float32(componentOf(to)), func(target *View, value float32) {
			color := get(target)
			component := uint8(clampFloat(value, 0, 255) + 0.5)
			switch index {
			case 0:
				color.R = component
			case 1:
				color.G = component
			case 2:
				color.B = component
			default:
				color.A = component
			}
			applyColor(target, color)
		})
	}
	for index := 0; index < 4; index++ {
		addColorComponent(index)
	}
}

func (v *View) appendAutoFilterTracks(
	add func(float32, float32, func(*View, float32)),
	from, to []Filter,
	get func(*View) []Filter,
	apply func(*View, []Filter),
) {
	count := min(len(from), len(to))
	fields := []struct {
		from, to func(Filter) float32
		set      func(*Filter, float32)
	}{
		{
			from: func(f Filter) float32 { return f.Blur },
			to:   func(f Filter) float32 { return f.Blur },
			set:  func(f *Filter, value float32) { f.Blur = max(value, 0) },
		},
		{
			from: func(f Filter) float32 { return f.Brightness },
			to:   func(f Filter) float32 { return f.Brightness },
			set: func(f *Filter, value float32) {
				f.Brightness = clampFloat(value, -1, 1)
			},
		},
		{
			from: func(f Filter) float32 { return f.Contrast },
			to:   func(f Filter) float32 { return f.Contrast },
			set: func(f *Filter, value float32) {
				f.Contrast = clampFloat(value, -1, 1)
			},
		},
		{
			from: func(f Filter) float32 { return f.Saturation },
			to:   func(f Filter) float32 { return f.Saturation },
			set: func(f *Filter, value float32) {
				f.Saturation = clampFloat(value, -1, 1)
			},
		},
		{
			from: func(f Filter) float32 { return f.Grayscale },
			to:   func(f Filter) float32 { return f.Grayscale },
			set: func(f *Filter, value float32) {
				f.Grayscale = clampFloat(value, 0, 1)
			},
		},
		{
			from: func(f Filter) float32 { return f.Sepia },
			to:   func(f Filter) float32 { return f.Sepia },
			set: func(f *Filter, value float32) {
				f.Sepia = clampFloat(value, 0, 1)
			},
		},
		{
			from: func(f Filter) float32 { return f.HueRotate },
			to:   func(f Filter) float32 { return f.HueRotate },
			set:  func(f *Filter, value float32) { f.HueRotate = value },
		},
	}
	for index := 0; index < count; index++ {
		for _, field := range fields {
			index, field := index, field
			add(
				field.from(from[index]),
				field.to(to[index]),
				func(target *View, value float32) {
					filters := append([]Filter(nil), get(target)...)
					if index >= len(filters) {
						return
					}
					field.set(&filters[index], value)
					apply(target, filters)
				},
			)
		}
	}
}

func (v *View) appendAutoShadowTracks(
	add func(float32, float32, func(*View, float32)),
	from, to []Shadow,
	get func(*View) []Shadow,
	apply func(*View, []Shadow),
) {
	count := min(len(from), len(to))
	for index := 0; index < count; index++ {
		index := index
		add(from[index].OffsetX, to[index].OffsetX, func(target *View, value float32) {
			shadows := append([]Shadow(nil), get(target)...)
			shadows[index].OffsetX = value
			apply(target, shadows)
		})
		add(from[index].OffsetY, to[index].OffsetY, func(target *View, value float32) {
			shadows := append([]Shadow(nil), get(target)...)
			shadows[index].OffsetY = value
			apply(target, shadows)
		})
		add(from[index].Blur, to[index].Blur, func(target *View, value float32) {
			shadows := append([]Shadow(nil), get(target)...)
			shadows[index].Blur = max(value, 0)
			apply(target, shadows)
		})
		add(from[index].Spread, to[index].Spread, func(target *View, value float32) {
			shadows := append([]Shadow(nil), get(target)...)
			shadows[index].Spread = value
			apply(target, shadows)
		})
		v.appendAutoColorTracks(
			add,
			from[index].Color,
			to[index].Color,
			func(target *View) Color {
				shadows := get(target)
				if index >= len(shadows) {
					return Color{}
				}
				return shadows[index].Color
			},
			func(target *View, color Color) {
				shadows := append([]Shadow(nil), get(target)...)
				if index >= len(shadows) {
					return
				}
				shadows[index].Color = color
				apply(target, shadows)
			},
		)
	}
}

func autoSurfaceEqual(left, right autoSurfaceTarget) bool {
	if left.background != right.background ||
		left.borderColor != right.borderColor ||
		left.borderWidth != right.borderWidth ||
		left.textColor != right.textColor ||
		left.radius != right.radius ||
		len(left.contentFilters) != len(right.contentFilters) ||
		len(left.backdropFilters) != len(right.backdropFilters) ||
		len(left.shadows) != len(right.shadows) {
		return false
	}
	for index := range left.contentFilters {
		if left.contentFilters[index] != right.contentFilters[index] {
			return false
		}
	}
	for index := range left.backdropFilters {
		if left.backdropFilters[index] != right.backdropFilters[index] {
			return false
		}
	}
	for index := range left.shadows {
		if left.shadows[index] != right.shadows[index] {
			return false
		}
	}
	return true
}

func (v *View) startAutoTransitionTracks(tracks []*propertyTrack) {
	v.autoTransitionToken++
	token := v.autoTransitionToken
	startPropertyAnimation(
		tracks,
		func() {
			if v.autoTransitionToken == token {
				v.clearAutoTransitionTarget()
			}
		},
		func() {
			if v.autoTransitionToken == token {
				v.clearAutoTransitionTarget()
			}
		},
	)
}

func (v *View) clearAutoTransitionTarget() {
	if v == nil {
		return
	}
	v.autoTargetSet = false
	v.autoTarget = ViewTransform{}
	v.autoSurfaceTarget = autoSurfaceTarget{}
	v.autoLayoutTarget = autoLayoutTarget{}
	v.autoTransitionToken++
}

func (v *View) cancelAutoTransition() {
	if v == nil {
		return
	}
	if v.autoTargetSet {
		if state, ok := v.frameAnimator.(*propertyAnimationState); ok &&
			state != nil && !state.finished {
			state.handle.Stop()
			state.finished = true
			state.clearTargetAnimators()
			if v.root != nil {
				v.root.stopAnimation(v, nil)
			}
		}
	}
	v.clearAutoTransitionTarget()
}

// SetScale changes the visual scale without changing layout bounds.
func (v *View) SetScale(scaleX, scaleY float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.ScaleX, t.ScaleY = scaleX, scaleY
	return v.SetTransform(t)
}

// SetRotation changes the visual rotation in degrees.
func (v *View) SetRotation(degrees float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.Rotation = degrees
	return v.SetTransform(t)
}

// SetTransformOrigin sets the normalized pivot used by scale and rotation.
func (v *View) SetTransformOrigin(x, y float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.TransformOriginX, t.TransformOriginY = clampUnit(x), clampUnit(y)
	return v.SetTransform(t)
}

// SetAlpha changes the visual opacity and applies recursively to descendants.
func (v *View) SetAlpha(alpha float32) *View {
	if v == nil {
		return nil
	}
	t := v.transformSnapshot()
	t.Alpha = clampUnit(alpha)
	return v.SetTransform(t)
}

// Alpha returns the View's local transform alpha.
func (v *View) Alpha() float32 {
	if v == nil {
		return 0
	}
	return v.transformSnapshot().Alpha
}

func (v *View) localTransformMatrix() Matrix {
	if v == nil {
		return IdentityMatrix()
	}
	return v.effectiveTransform().matrix(v.measuredW, v.measuredH)
}

func (v *View) localProjectiveMatrix() ProjectiveMatrix {
	if v == nil {
		return IdentityProjectiveMatrix()
	}
	return v.effectiveTransform().projectiveMatrix(v.measuredW, v.measuredH)
}

func (v *View) absoluteMatrix() Matrix {
	if v == nil {
		return IdentityMatrix()
	}
	local := TranslationMatrix(v.bounds.Left, v.bounds.Top).Multiply(v.localTransformMatrix())
	if v.parent == nil {
		return local
	}
	parent := v.parent.View.absoluteMatrix().
		Multiply(TranslationMatrix(v.parent.padding.Left, v.parent.padding.Top))
	return parent.Multiply(local)
}
