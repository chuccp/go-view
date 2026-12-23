package view

import "time"

// VisualState is the resolved interaction state used by stateful styles.
type VisualState uint8

const (
	VisualStateNormal VisualState = iota
	VisualStateHover
	VisualStateFocused
	VisualStatePressed
	VisualStateDisabled
	VisualStateSelected
	VisualStateInvalid
	VisualStateReadOnly
	VisualStateLoading
)

// SurfaceStyle describes the state-dependent surface of a view. The legacy
// Fill/Text/Border/BorderWidth/Radius/Elevation fields remain the fast path.
// Optional lists and pointers extend the state to background layers, explicit
// borders, shadows, filters, visual transforms and explicitly allowed layout
// values; nil means that aspect inherits the View's regular configuration.
type SurfaceStyle struct {
	Fill        Color
	Text        Color
	Border      Color
	BorderWidth float32
	Radius      float32
	Elevation   float32

	BackgroundLayers []BackgroundLayer
	BoxBorder        *BoxBorder
	Shadows          []Shadow
	ContentFilters   []Filter
	BackdropFilters  []Filter
	Transform        *StateTransform
	Layout           *StateLayout
}

// StateStyleSet contains shared visual states. A set is immutable after it is
// installed; components should reuse one pointer for equivalent controls.
type StateStyleSet struct {
	Normal   SurfaceStyle
	Hover    SurfaceStyle
	Focused  SurfaceStyle
	Pressed  SurfaceStyle
	Disabled SurfaceStyle
	Selected SurfaceStyle
	Invalid  SurfaceStyle
	ReadOnly SurfaceStyle
	Loading  SurfaceStyle

	Layer      Color
	Opacity    StateOpacities
	Transition time.Duration
	Ripple     bool
}

// StateStyle resolves the surface for state.
func (s *StateStyleSet) StateStyle(state VisualState) SurfaceStyle {
	if s == nil {
		return SurfaceStyle{}
	}
	switch state {
	case VisualStateHover:
		return s.Hover
	case VisualStateFocused:
		return s.Focused
	case VisualStatePressed:
		return s.Pressed
	case VisualStateDisabled:
		return s.Disabled
	case VisualStateSelected:
		return s.Selected
	case VisualStateInvalid:
		return s.Invalid
	case VisualStateReadOnly:
		return s.ReadOnly
	case VisualStateLoading:
		return s.Loading
	default:
		return s.Normal
	}
}

// LayerOpacity resolves the state-layer opacity for state.
func (s *StateStyleSet) LayerOpacity(state VisualState) float32 {
	if s == nil || state == VisualStateDisabled {
		return 0
	}
	switch state {
	case VisualStateHover:
		return clampUnit(s.Opacity.Hover)
	case VisualStateFocused:
		return clampUnit(s.Opacity.Focus)
	case VisualStatePressed:
		return clampUnit(s.Opacity.Pressed)
	default:
		return 0
	}
}

// StateStyleProvider resolves a state style against the current theme.
// ResolveStateStyle is called on the UI thread during construction and theme
// changes, never during draw.
type StateStyleProvider interface {
	ResolveStateStyle(v *View, theme *Theme) *StateStyleSet
}

type visualStyleState struct {
	set      *StateStyleSet
	provider StateStyleProvider

	current SurfaceStyle
	from    SurfaceStyle
	target  SurfaceStyle
	state   VisualState

	layer      float32
	layerFrom  float32
	layerTo    float32
	elapsed    time.Duration
	duration   time.Duration
	animating  bool
	styleValid bool

	rippleActive   bool
	rippleReleased bool
	rippleOriginX  float32
	rippleOriginY  float32
	rippleRadius   float32
	rippleOpacity  float32
	rippleElapsed  time.Duration
	rippleFadeTime time.Duration
	rippleGrow     time.Duration
	rippleFade     time.Duration

	resolved      resolvedDrawStyle
	resolvedValid bool

	layoutBase    stateLayoutBase
	layoutBaseSet bool
}

type stateLayoutBase struct {
	lp      LayoutParams
	padding Insets
}

type resolvedDrawStyle struct {
	fill        Color
	text        Color
	border      Color
	borderWidth float32
	radius      float32
	elevation   float32

	backgroundLayers []BackgroundLayer
	backgroundSet    bool
	boxBorder        *BoxBorder
	boxBorderSet     bool
	shadows          []Shadow
	shadowsSet       bool
	contentFilters   []Filter
	contentSet       bool
	backdropFilters  []Filter
	backdropSet      bool
}

// SetStateStyle installs a static shared visual state set.
func (v *View) SetStateStyle(style *StateStyleSet) {
	if v == nil {
		return
	}
	if style == nil {
		v.ClearStateStyle()
		return
	}
	v.restoreStateLayout()
	v.visual = &visualStyleState{set: style}
	v.commitFlags.Or(uint32(commitResolveVisualStyle))
	v.Invalidate()
}

// SetStateStyleProvider installs a theme-dependent visual state provider.
func (v *View) SetStateStyleProvider(provider StateStyleProvider) {
	if v == nil {
		return
	}
	if provider == nil {
		v.ClearStateStyle()
		return
	}
	v.restoreStateLayout()
	v.visual = &visualStyleState{provider: provider}
	v.commitFlags.Or(uint32(commitResolveVisualStyle))
	v.Invalidate()
}

// ClearStateStyle removes state styling and returns rendering to the legacy
// background/faces behavior.
func (v *View) ClearStateStyle() {
	if v == nil || v.visual == nil {
		return
	}
	if v.root != nil {
		v.root.stopVisualAnimation(v)
	}
	v.clearRipple()
	v.restoreStateLayout()
	v.visual = nil
	v.Invalidate()
}

// RefreshStateStyle re-resolves the installed provider without animating. Use
// this when a component-specific state such as an error flag changes.
func (v *View) RefreshStateStyle() {
	if v == nil || v.visual == nil {
		return
	}
	v.commitFlags.Or(uint32(commitResolveVisualStyle))
	v.Invalidate()
}

// CurrentVisualState returns the logical interaction state used by
// StateStyleSet.
func (v *View) CurrentVisualState() VisualState {
	if v == nil || v.isDisabled() {
		return VisualStateDisabled
	}
	if v.pressed {
		return VisualStatePressed
	}
	if v.HasFocus() {
		return VisualStateFocused
	}
	if v.hovered {
		return VisualStateHover
	}
	if v.invalid {
		return VisualStateInvalid
	}
	if v.selected {
		return VisualStateSelected
	}
	if v.loading {
		return VisualStateLoading
	}
	if v.readOnly {
		return VisualStateReadOnly
	}
	return VisualStateNormal
}

// SetSelected changes the semantic selected state.
func (v *View) SetSelected(selected bool) *View {
	if v == nil || v.selected == selected {
		return v
	}
	v.selected = selected
	v.refreshVisualState(true)
	return v
}

// IsSelected reports the semantic selected state.
func (v *View) IsSelected() bool { return v != nil && v.selected }

// SetInvalid changes the semantic validation state.
func (v *View) SetInvalid(invalid bool) *View {
	if v == nil || v.invalid == invalid {
		return v
	}
	v.invalid = invalid
	v.refreshVisualState(true)
	return v
}

// IsInvalid reports the semantic validation state.
func (v *View) IsInvalid() bool { return v != nil && v.invalid }

// SetReadOnly changes the semantic read-only state.
func (v *View) SetReadOnly(readOnly bool) *View {
	if v == nil || v.readOnly == readOnly {
		return v
	}
	v.readOnly = readOnly
	v.refreshVisualState(true)
	return v
}

// IsReadOnly reports the semantic read-only state.
func (v *View) IsReadOnly() bool { return v != nil && v.readOnly }

// SetLoading changes the semantic loading state.
func (v *View) SetLoading(loading bool) *View {
	if v == nil || v.loading == loading {
		return v
	}
	v.loading = loading
	v.refreshVisualState(true)
	return v
}

// IsLoading reports the semantic loading state.
func (v *View) IsLoading() bool { return v != nil && v.loading }

// CurrentSurfaceStyle returns the currently interpolated surface style.
func (v *View) CurrentSurfaceStyle() (SurfaceStyle, bool) {
	if v == nil || v.visual == nil || !v.visual.styleValid {
		return SurfaceStyle{}, false
	}
	return v.visual.current, true
}

// CurrentStateStyleSet returns the resolved shared style set, or nil when no
// state style is installed.
func (v *View) CurrentStateStyleSet() *StateStyleSet {
	if v == nil || v.visual == nil {
		return nil
	}
	return v.visual.set
}

// CurrentStateLayerOpacity returns the current interpolated state-layer
// opacity.
func (v *View) CurrentStateLayerOpacity() float32 {
	if v == nil || v.visual == nil || !v.visual.styleValid {
		return 0
	}
	return clampUnit(v.visual.layer)
}

func (v *View) currentRipple() (originX, originY, radius, opacity float32, ok bool) {
	if v == nil || v.visual == nil || !v.visual.rippleActive {
		return 0, 0, 0, 0, false
	}
	return v.visual.rippleOriginX, v.visual.rippleOriginY,
		v.visual.rippleRadius, v.visual.rippleOpacity, true
}

func (v *View) startRippleAt(windowX, windowY float32) {
	if v == nil || v.visual == nil || v.visual.set == nil || !v.visual.set.Ripple ||
		v.root == nil || !v.root.supportsFrameAnimation() {
		return
	}
	b := v.absoluteBounds()
	// Ripple geometry is drawn in View-local coordinates before the framework
	// translates into the padded content area. Do not subtract padding here.
	originX := windowX - b.Left
	originY := windowY - b.Top
	v.visual.rippleOriginX = clampFloat(originX, 0, v.measuredW)
	v.visual.rippleOriginY = clampFloat(originY, 0, v.measuredH)
	v.visual.rippleActive = true
	v.visual.rippleReleased = false
	v.visual.rippleRadius = 0
	v.visual.rippleOpacity = 0
	v.visual.rippleElapsed = 0
	v.visual.rippleFadeTime = 0
	v.visual.rippleGrow = motionOfTheme(v.Theme()).Long
	v.visual.rippleFade = motionOfTheme(v.Theme()).Short
	v.root.startVisualAnimation(v)
}

func (v *View) releaseRipple() {
	if v == nil || v.visual == nil || !v.visual.rippleActive || v.visual.rippleReleased {
		return
	}
	v.visual.rippleReleased = true
	v.visual.rippleFadeTime = 0
	if v.root != nil {
		v.root.startVisualAnimation(v)
	}
}

func (v *View) clearRipple() {
	if v == nil || v.visual == nil {
		return
	}
	v.visual.rippleActive = false
	v.visual.rippleReleased = false
	v.visual.rippleRadius = 0
	v.visual.rippleOpacity = 0
}

// IsHovered reports whether the pointer currently targets v.
func (v *View) IsHovered() bool { return v != nil && v.hovered }

// IsPressed reports whether the primary pointer is currently pressed on v.
func (v *View) IsPressed() bool { return v != nil && v.pressed }

func (v *View) stateStyleSet(theme *Theme) *StateStyleSet {
	if v == nil || v.visual == nil {
		return nil
	}
	if v.visual.provider != nil {
		v.visual.set = v.visual.provider.ResolveStateStyle(v, theme)
	}
	return v.visual.set
}

func (v *View) resolveVisualStyle() {
	if v == nil || v.visual == nil {
		return
	}
	if v.visual.provider != nil {
		v.visual.set = v.visual.provider.ResolveStateStyle(v, themeOf(v.ctx))
	}
	v.applyResolvedVisualStyle(false)
}

func (v *View) applyResolvedVisualStyle(animate bool) {
	if v == nil || v.visual == nil {
		return
	}
	if v.visual.provider != nil && !v.visual.styleValid {
		v.visual.set = v.visual.provider.ResolveStateStyle(v, themeOf(v.ctx))
	}
	set := v.visual.set
	if set == nil {
		if v.root != nil {
			v.root.stopVisualAnimation(v)
		}
		v.restoreStateLayout()
		v.visual.styleValid = false
		v.visual.resolvedValid = false
		v.Invalidate()
		return
	}

	state := v.CurrentVisualState()
	target := cloneSurfaceStyle(set.StateStyle(state))
	targetLayer := set.LayerOpacity(state)
	data := v.visual
	if !data.styleValid {
		data.current = target
		data.from = target
		data.target = target
		data.layer = targetLayer
		data.layerFrom = targetLayer
		data.layerTo = targetLayer
		data.state = state
		data.animating = false
		data.styleValid = true
		v.applyStateLayout(target.Layout)
		v.cacheResolvedDrawStyle()
		v.Invalidate()
		return
	}

	duration := set.Transition
	if state == VisualStateDisabled || duration <= 0 || !animate || v.root == nil ||
		!v.root.supportsFrameAnimation() {
		data.current = target
		data.target = target
		data.layer = targetLayer
		data.layerTo = targetLayer
		data.state = state
		data.animating = false
		v.applyStateLayout(target.Layout)
		v.finishVisualAnimation()
		if v.root != nil {
			v.root.stopVisualAnimation(v)
		}
		v.Invalidate()
		return
	}
	if data.state == state && surfaceStyleEqual(data.target, target) && data.layerTo == targetLayer {
		return
	}

	data.from = cloneSurfaceStyle(data.current)
	data.target = target
	data.layerFrom = data.layer
	data.layerTo = targetLayer
	data.state = state
	data.elapsed = 0
	data.duration = duration
	data.animating = true
	v.cacheResolvedDrawStyle()
	v.root.startVisualAnimation(v)
	v.Invalidate()
}

func (v *View) refreshVisualState(animate bool) {
	if v == nil {
		return
	}
	if v.visual != nil {
		v.applyResolvedVisualStyle(animate)
	}
	v.updateStateListAnimator()
}

func advanceVisualEffects(v *View, frame FrameTime) bool {
	if v == nil || v.visual == nil {
		return false
	}
	data := v.visual
	needsFrame := false
	styleChanged := false
	if data.animating {
		styleChanged = true
		data.elapsed += frame.Delta
		progress := float32(1)
		if data.duration > 0 {
			progress = float32(data.elapsed) / float32(data.duration)
		}
		if progress >= 1 {
			data.current = cloneSurfaceStyle(data.target)
			data.layer = data.layerTo
			data.animating = false
			v.applyStateLayout(data.current.Layout)
		} else {
			if progress < 0 {
				progress = 0
			}
			progress = easeOutCubic(progress)
			data.current = mixSurfaceStyle(data.from, data.target, progress)
			data.layer = data.layerFrom + (data.layerTo-data.layerFrom)*progress
			v.applyStateLayout(data.current.Layout)
			needsFrame = true
		}
	}
	if data.rippleActive {
		data.rippleElapsed += frame.Delta
		grow := float32(1)
		if data.rippleGrow > 0 {
			grow = float32(data.rippleElapsed) / float32(data.rippleGrow)
		}
		grow = clampUnit(grow)
		content := v.contentRect()
		maxX := max(data.rippleOriginX, content.Width()-data.rippleOriginX)
		maxY := max(data.rippleOriginY, content.Height()-data.rippleOriginY)
		data.rippleRadius = sqrtf(maxX*maxX+maxY*maxY) * easeOutCubic(grow)
		data.rippleOpacity = 0.14 * easeOutCubic(grow)
		if grow < 1 {
			needsFrame = true
		}
		if data.rippleReleased {
			data.rippleFadeTime += frame.Delta
			fade := float32(1)
			if data.rippleFade > 0 {
				fade = float32(data.rippleFadeTime) / float32(data.rippleFade)
			}
			fade = clampUnit(fade)
			data.rippleOpacity *= 1 - fade
			if fade >= 1 {
				data.rippleActive = false
				data.rippleReleased = false
				data.rippleRadius = 0
				data.rippleOpacity = 0
				needsFrame = data.animating
			} else {
				needsFrame = true
			}
		}
	}
	if styleChanged && data.styleValid {
		v.cacheResolvedDrawStyle()
	}
	return needsFrame
}

func (v *View) finishVisualAnimation() {
	if v == nil || v.visual == nil {
		return
	}
	data := v.visual
	if data.animating {
		data.current = data.target
		data.layer = data.layerTo
		data.animating = false
	}
	v.cacheResolvedDrawStyle()
	v.clearRipple()
	v.Invalidate()
}

func (v *View) stopVisualAnimation() {
	if v == nil || v.visual == nil {
		return
	}
	v.visual.animating = false
	v.clearRipple()
	if v.root != nil {
		v.root.stopVisualAnimation(v)
	}
	v.Invalidate()
}

func easeOutCubic(t float32) float32 {
	u := 1 - t
	return 1 - u*u*u
}

func clampUnit(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func motionOfTheme(theme *Theme) MotionScale {
	if theme != nil && theme.Motion.Medium > 0 {
		return theme.Motion
	}
	return MotionScale{
		Short:  100 * time.Millisecond,
		Medium: 200 * time.Millisecond,
		Long:   300 * time.Millisecond,
	}
}

func sqrtf(v float32) float32 {
	if v <= 0 {
		return 0
	}
	// Newton iterations are sufficient for a bounded DIP-space value and avoid
	// a float64 conversion in every ripple frame.
	x := v
	for i := 0; i < 6; i++ {
		x = 0.5 * (x + v/x)
	}
	return x
}

func (v *View) resolvedFill() Color {
	if v == nil {
		return Transparent
	}
	if style, ok := v.cachedDrawStyle(); ok {
		return style.fill
	}
	return v.backgroundForState()
}

func (v *View) resolvedBorder() (float32, Color) {
	if v == nil {
		return 0, Transparent
	}
	if style, ok := v.cachedDrawStyle(); ok {
		return style.borderWidth, style.border
	}
	return v.borderWidth, v.borderColor
}

func (v *View) resolvedRadius() float32 {
	if v == nil {
		return 0
	}
	if style, ok := v.cachedDrawStyle(); ok {
		return style.radius
	}
	radius := v.radius
	if v.measuredW > 0 && v.measuredH > 0 {
		radius = min(radius, min(v.measuredW, v.measuredH)/2)
	}
	return max(radius, 0)
}

func (v *View) resolvedElevation() float32 {
	if v == nil {
		return 0
	}
	if style, ok := v.cachedDrawStyle(); ok {
		return style.elevation
	}
	return max(v.transformSnapshot().Elevation, 0)
}

func (v *View) cachedDrawStyle() (resolvedDrawStyle, bool) {
	if v == nil || v.visual == nil {
		return resolvedDrawStyle{}, false
	}
	if !v.visual.resolvedValid {
		v.cacheResolvedDrawStyle()
	}
	return v.visual.resolved, v.visual.resolvedValid
}

func (v *View) cacheResolvedDrawStyle() {
	if v == nil || v.visual == nil || !v.visual.styleValid {
		if v != nil && v.visual != nil {
			v.visual.resolvedValid = false
		}
		return
	}
	s := v.visual.current
	style := resolvedDrawStyle{
		fill:        s.Fill,
		text:        s.Text,
		border:      s.Border,
		borderWidth: s.BorderWidth,
		radius:      s.Radius,
		elevation:   max(s.Elevation, 0),
	}
	if s.BackgroundLayers != nil {
		style.backgroundSet = true
		for _, layer := range s.BackgroundLayers {
			style.backgroundLayers = append(style.backgroundLayers, cloneBackgroundLayer(layer))
		}
	}
	if s.BoxBorder != nil {
		style.boxBorderSet = true
		style.boxBorder = cloneBoxBorder(s.BoxBorder)
	}
	if s.Shadows != nil {
		style.shadowsSet = true
		style.shadows = append([]Shadow(nil), s.Shadows...)
	}
	if s.ContentFilters != nil {
		style.contentSet = true
		style.contentFilters = append([]Filter(nil), s.ContentFilters...)
	}
	if s.BackdropFilters != nil {
		style.backdropSet = true
		style.backdropFilters = append([]Filter(nil), s.BackdropFilters...)
	}
	if v.bgSet {
		style.fill = v.bg
	}
	if v.borderSet {
		style.borderWidth = v.borderWidth
		style.border = v.borderColor
	}
	if v.radiusSet {
		style.radius = v.radius
	}
	if v.measuredW > 0 && v.measuredH > 0 {
		style.radius = min(style.radius, min(v.measuredW, v.measuredH)/2)
	}
	style.radius = max(style.radius, 0)
	v.visual.resolved = style
	v.visual.resolvedValid = true
}

func (v *View) resolvedBackgroundLayers() []BackgroundLayer {
	if v == nil {
		return nil
	}
	if style, ok := v.cachedDrawStyle(); ok && style.backgroundSet {
		return style.backgroundLayers
	}
	return v.backgroundLayers
}

func (v *View) resolvedBoxBorder() *BoxBorder {
	if v == nil {
		return nil
	}
	if style, ok := v.cachedDrawStyle(); ok && style.boxBorderSet {
		return style.boxBorder
	}
	return v.boxBorder
}

func (v *View) resolvedShadows() []Shadow {
	if v == nil {
		return nil
	}
	if style, ok := v.cachedDrawStyle(); ok && style.shadowsSet {
		return style.shadows
	}
	return v.shadows
}

func (v *View) resolvedContentFilters() []Filter {
	if v == nil {
		return nil
	}
	if style, ok := v.cachedDrawStyle(); ok && style.contentSet {
		return style.contentFilters
	}
	return v.contentFilters
}

func (v *View) resolvedBackdropFilters() []Filter {
	if v == nil {
		return nil
	}
	if style, ok := v.cachedDrawStyle(); ok && style.backdropSet {
		return style.backdropFilters
	}
	return v.backdropFilters
}

func (v *View) effectiveTransform() ViewTransform {
	base := v.transformSnapshot()
	if v != nil && v.visual != nil && v.visual.styleValid && v.visual.current.Transform != nil {
		return v.visual.current.Transform.resolve(base)
	}
	return base
}

// applyStateLayout applies the explicitly allowed layout properties from a
// resolved state style. The regular layout is captured once and restored when
// the state no longer supplies a Layout override.
func (v *View) applyStateLayout(layout *StateLayout) {
	if v == nil || v.visual == nil {
		return
	}
	data := v.visual
	if layout == nil {
		v.restoreStateLayout()
		return
	}
	if !data.layoutBaseSet {
		data.layoutBase = stateLayoutBase{lp: v.lp.clone(), padding: v.padding}
		data.layoutBaseSet = true
	}
	base := data.layoutBase
	nextLP := v.lp
	nextLP.Width = base.lp.Width
	nextLP.Height = base.lp.Height
	nextLP.WidthLength = base.lp.WidthLength
	nextLP.HeightLength = base.lp.HeightLength
	nextLP.Margins = base.lp.Margins
	if layout.Width.isSet() {
		nextLP.Width = WrapContent
		nextLP.WidthLength = layout.Width
	}
	if layout.Height.isSet() {
		nextLP.Height = WrapContent
		nextLP.HeightLength = layout.Height
	}
	if layout.Margins != nil {
		nextLP.Margins = *layout.Margins
	}
	nextPadding := base.padding
	if layout.Padding != nil {
		nextPadding = *layout.Padding
	}
	layoutChanged := nextLP.Width != v.lp.Width ||
		nextLP.Height != v.lp.Height ||
		nextLP.WidthLength != v.lp.WidthLength ||
		nextLP.HeightLength != v.lp.HeightLength ||
		nextLP.Margins != v.lp.Margins ||
		nextPadding != v.padding
	if !layoutChanged {
		return
	}
	v.lp.Width = nextLP.Width
	v.lp.Height = nextLP.Height
	v.lp.WidthLength = nextLP.WidthLength
	v.lp.HeightLength = nextLP.HeightLength
	v.lp.Margins = nextLP.Margins
	v.padding = nextPadding
	v.RequestLayout()
	v.noteLayoutAnimation()
	v.Invalidate()
}

func (v *View) restoreStateLayout() {
	if v == nil || v.visual == nil || !v.visual.layoutBaseSet {
		return
	}
	base := v.visual.layoutBase
	v.visual.layoutBaseSet = false
	v.lp.Width = base.lp.Width
	v.lp.Height = base.lp.Height
	v.lp.WidthLength = base.lp.WidthLength
	v.lp.HeightLength = base.lp.HeightLength
	v.lp.Margins = base.lp.Margins
	v.padding = base.padding
	v.RequestLayout()
	v.Invalidate()
}
