package view

import (
	"reflect"
	"sync"
	"sync/atomic"
	"time"
)

var (
	nextAccessibilityID atomic.Uint64
	nextSceneViewID     atomic.Uint64
)

type viewCommitFlag uint32

const (
	commitVisibilityChanged viewCommitFlag = 1 << iota
	commitEnabledChanged
	commitStyleSubtreeChanged
	commitInteractionChanged
	commitResolveVisualStyle
)

// View is a retained node in a Window's view tree. A View may have children;
// ViewGroup adds the container API on top.
type View struct {
	ctx     Context
	content any

	id      int
	sceneID uint64
	tag     string
	parent  *ViewGroup
	root    *viewRoot

	uiRoot         atomic.Pointer[viewRoot]
	stateVersion   atomic.Uint64
	commitFlags    atomic.Uint32
	pendingRefresh atomic.Uint32

	// children are stored on the base so drawing and traversal do not need to
	// type-assert every node.
	children         []*View
	layerChildren    []*View
	arrangedChildren []*View

	lp                 LayoutParams
	visibility         Visibility
	enabled            bool
	clickable          bool
	focusable          bool
	pointerTransparent bool
	windowDrag         bool
	dragDrop           DragDropHandler
	cursor             CursorShape
	cursorSet          bool
	padding            Insets
	minWidth           float32
	minHeight          float32
	minHeightSet       bool
	minWidthLength     Length
	minHeightLength    Length
	maxWidth           float32
	maxHeight          float32
	maxWidthLength     Length
	maxHeightLength    Length
	aspectRatio        float32
	visualOverflow     Insets
	overflowX          OverflowMode
	overflowY          OverflowMode
	clipPath           *Path
	clipRounded        bool
	clipRadii          CornerRadii
	contentFilters     []Filter
	backdropFilters    []Filter
	blendMode          BlendMode
	mask               *ViewMask
	shader             *CustomShader

	bg                   Color
	bgSet                bool
	backgroundLayers     []BackgroundLayer
	borderWidth          float32
	borderColor          Color
	borderSet            bool
	borderDashed         bool
	borderDash           float32
	borderGap            float32
	boxBorder            *BoxBorder
	shadows              []Shadow
	radius               float32
	radiusSet            bool
	cornerRadii          CornerRadii
	cornerRadiiSet       bool
	textColor            Color
	textRole             textColorRole
	fontSize             float32
	bold                 bool
	fontWeight           int
	fontFamily           string
	fontFamilies         *FontFamilySet
	italic               bool
	underline            bool
	strikeThrough        bool
	lineHeight           float32
	lineHeightMultiplier float32
	letterSpacing        float32
	textAlign            Align
	label                string
	tooltip              string
	tooltipDelay         time.Duration
	accessible           bool
	accessibilityID      uint64
	accessibilityRole    AccessibilityRole
	contentDescription   string
	accessibilityValue   string
	liveRegion           AccessibilityLiveRegion

	hasFaces bool
	faces    [3]Color // normal, hover, pressed

	visual                 *visualStyleState
	configState            bool
	configApplied          bool
	baseConfig             ViewConfig
	xmlSetter              XMLAttributeSetter
	animationPending       bool
	frameAnimator          FrameAnimator
	stateListAnimator      *StateListAnimator
	layoutTransition       *LayoutTransition
	animateLayoutChanges   bool
	autoTransition         AutoTransition
	autoTransitionDepth    uint8
	autoTarget             ViewTransform
	autoSurfaceTarget      autoSurfaceTarget
	autoLayoutTarget       autoLayoutTarget
	autoTargetSet          bool
	autoTransitionToken    uint64
	containerRules         *ContainerResponsiveRuleSet
	containerRuleSnapshot  *responsiveViewSnapshot
	containerRuleSelection *ContainerResponsiveRule
	containerRuleError     error
	containerRuleApplied   uint64
	constraintArea         bool
	constraintSize         Size
	constraintSizeValid    bool
	responsiveApplying     bool
	stateSlots             []stateCommitter

	measured           bool
	measuredW          float32
	measuredH          float32
	lastWidthSpec      MeasureSpec
	lastHeightSpec     MeasureSpec
	layoutRequested    bool
	layoutDirty        bool
	layoutSelfDirty    bool
	layoutSubtreeDirty bool
	relayoutBoundary   bool
	bounds             Rect
	translationX       float32
	translationY       float32
	transform          ViewTransform
	sceneNode          renderNode

	focusVisible bool
	hovered      bool
	pressed      bool
	selected     bool
	invalid      bool
	readOnly     bool
	loading      bool

	listeners     map[EventType][]listenerEntry
	propListeners map[EventType]EventListener
	listenerSeq   int
	eventMu       sync.Mutex
	eventsActive  bool

	filters   []eventFilterEntry
	filterSeq int
}

// eventFilterEntry runs before a widget's built-in handler for one event type.
type eventFilterEntry struct {
	id  int
	typ EventType
	sub *eventSubscription
}

// ViewRef is implemented by *View and every widget that embeds *View. It is
// the parameter type for APIs that accept any widget despite Go's lack of
// inheritance.
type ViewRef interface {
	BaseView() *View
}

// BaseView returns the underlying View.
func (v *View) BaseView() *View { return v }

// NewView creates an empty retained view.
func NewView(ctx Context) *View {
	v := &View{
		ctx:             ctx,
		tag:             "View",
		enabled:         true,
		visibility:      Visible,
		accessible:      true,
		accessibilityID: nextAccessibilityID.Add(1),
		transform:       DefaultViewTransform(),
	}
	v.sceneNode.id = nextSceneViewID.Add(1)
	v.sceneID = v.sceneNode.id
	return v
}

// NewCustomView creates a view whose behavior is implemented by content.
// content may implement Measurer, Drawer, Touch handlers, and so on. The view
// tag defaults to the widget's Go type name, such as "TextView".
func NewCustomView(ctx Context, content any) *View {
	v := NewView(ctx)
	v.content = content
	v.tag = "" // derive from content, which widgets may replace after construction
	return v
}

func widgetTagName(content any) string {
	if content == nil {
		return ""
	}
	typ := reflect.TypeOf(content)
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return typ.Name()
}

// Context returns the window context that owns the view.
func (v *View) Context() Context { return v.ctx }

// Theme returns the current theme.
func (v *View) Theme() *Theme { return themeOf(v.ctx) }

// Density returns the window DPI scale.
func (v *View) Density() float32 { return densityOf(v.ctx) }

// Resources returns the resources attached to the window, or nil.
func (v *View) Resources() *Resources {
	if v == nil || v.ctx == nil {
		return nil
	}
	return v.ctx.Resources()
}

// SetID gives the view an identity for FindViewById and state restoration.
func (v *View) SetID(id int) *View {
	v.id = id
	return v
}

// GetID returns the view's identity.
func (v *View) GetID() int { return v.id }

// SceneID is a stable identity for the lifetime of this View object. Render
// diagnostics and scene caching use it across frames.
func (v *View) SceneID() uint64 {
	if v == nil {
		return 0
	}
	return v.sceneNode.id
}

// SetTag overrides the view's element tag, which defaults to the widget type
// name ("TextView", "Button", "LinearLayout"). Tags are not unique: every
// instance of a widget type shares one, and custom view types may reuse a tag
// such as "div".
func (v *View) SetTag(tag string) *View {
	if v != nil {
		v.tag = tag
	}
	return v
}

// GetTag returns the view's element tag.
func (v *View) GetTag() string {
	if v == nil {
		return ""
	}
	if v.tag != "" {
		return v.tag
	}
	return widgetTagName(v.content)
}

// SetLayoutParams replaces the view's layout parameters.
func (v *View) SetLayoutParams(p LayoutParams) *View {
	v.lp = p.clone()
	if v.parent != nil {
		v.parent.View.layerChildren = nil
		v.parent.View.arrangedChildren = nil
	}
	v.RequestLayout()
	v.RequestComposition()
	return v
}

// LayoutParams returns a copy of the view's layout parameters.
func (v *View) LayoutParams() LayoutParams { return v.lp.clone() }

// SetWidth sets the requested width in DIPs.
func (v *View) SetWidth(dp float32) *View {
	if dp > 0 && finiteFloat(dp) == dp &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			width: true,
			value: autoLayoutTarget{width: dp},
		}) {
		return v
	}
	v.lp.Width = dp
	v.lp.WidthLength = Length{}
	v.RequestLayout()
	return v
}

// SetHeight sets the requested height in DIPs.
func (v *View) SetHeight(dp float32) *View {
	if dp > 0 && finiteFloat(dp) == dp &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			height: true,
			value:  autoLayoutTarget{height: dp},
		}) {
		return v
	}
	v.lp.Height = dp
	v.lp.HeightLength = Length{}
	v.RequestLayout()
	return v
}

// SetSize sets the requested width and height in DIPs.
func (v *View) SetSize(w, h float32) *View {
	if w > 0 && h > 0 && finiteFloat(w) == w && finiteFloat(h) == h &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			width: true, height: true,
			value: autoLayoutTarget{width: w, height: h},
		}) {
		return v
	}
	v.lp.Width, v.lp.Height = w, h
	v.lp.WidthLength, v.lp.HeightLength = Length{}, Length{}
	v.RequestLayout()
	return v
}

// Fill makes the view fill its parent's content area.
func (v *View) Fill() *View {
	v.lp.Width, v.lp.Height = MatchParent, MatchParent
	v.lp.WidthLength, v.lp.HeightLength = Length{}, Length{}
	v.RequestLayout()
	return v
}

// SetMargins sets the space around the view in DIPs.
func (v *View) SetMargins(l, t, r, b float32) *View {
	margins := Insets{Left: l, Top: t, Right: r, Bottom: b}
	if autoLayoutInsetsFinite(margins) &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			margins: true,
			value:   autoLayoutTarget{margins: margins},
		}) {
		return v
	}
	v.lp.Margins = Insets{Left: l, Top: t, Right: r, Bottom: b}
	v.RequestLayout()
	return v
}

// SetPadding sets the space inside the view's edges, in DIPs.
func (v *View) SetPadding(left, top, right, bottom float32) *View {
	padding := Insets{Left: left, Top: top, Right: right, Bottom: bottom}
	if autoLayoutInsetsFinite(padding) &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			padding: true,
			value:   autoLayoutTarget{padding: padding},
		}) {
		return v
	}
	v.padding = Insets{Left: left, Top: top, Right: right, Bottom: bottom}
	v.RequestLayout()
	return v
}

// Padding sets the padding CSS-style: all sides, vertical/horizontal, or
// top/right/bottom/left.
func (v *View) Padding(values ...float32) *View {
	padding := v.padding
	switch len(values) {
	case 0:
	case 1:
		padding = Insets{values[0], values[0], values[0], values[0]}
	case 2:
		padding = Insets{values[1], values[0], values[1], values[0]}
	case 3:
		padding = Insets{values[1], values[0], values[1], values[2]}
	default:
		padding = Insets{Left: values[3], Top: values[0], Right: values[1], Bottom: values[2]}
	}
	if autoLayoutInsetsFinite(padding) &&
		v.startAutoLayoutTransition(autoLayoutChanges{
			padding: true,
			value:   autoLayoutTarget{padding: padding},
		}) {
		return v
	}
	v.padding = padding
	v.RequestLayout()
	return v
}

// PaddingInsets returns the current padding.
func (v *View) PaddingInsets() Insets { return v.padding }

// SetVisibility sets whether the view is drawn and takes space.
func (v *View) SetVisibility(vis Visibility) *View {
	return v.setVisibility(vis, true)
}

// SetVisibilityNoLayout changes visibility for overlapping pages whose parent
// layout does not depend on the child's visibility, such as tabs in a
// FrameLayout. Both states must already have valid bounds.
func (v *View) SetVisibilityNoLayout(vis Visibility) *View {
	return v.setVisibility(vis, false)
}

func (v *View) setVisibility(vis Visibility, requestLayout bool) *View {
	if v.visibility == vis {
		return v
	}
	v.visibility = vis
	v.commitFlags.Or(uint32(commitVisibilityChanged))
	if requestLayout {
		v.RequestLayout()
	} else {
		v.Invalidate()
	}
	return v
}

func (v *View) notifyVisibilityChanged() {
	if v == nil {
		return
	}
	if h, ok := v.content.(VisibilityHandler); ok {
		h.OnVisibilityChanged(v)
	}
	for _, child := range v.children {
		child.notifyVisibilityChanged()
	}
}

// GetVisibility returns the view's visibility.
func (v *View) GetVisibility() Visibility { return v.visibility }

// SetAccessible controls whether the view participates in accessibility.
func (v *View) SetAccessible(accessible bool) *View {
	if v != nil {
		v.accessible = accessible
	}
	return v
}

// SetAccessibilityRole overrides the inferred widget role.
func (v *View) SetAccessibilityRole(role AccessibilityRole) *View {
	if v != nil {
		v.accessibilityRole = role
	}
	return v
}

// SetAccessibilityValue sets a semantic value separate from visible text.
func (v *View) SetAccessibilityValue(value string) *View {
	if v != nil {
		v.accessibilityValue = value
	}
	return v
}

// SetEnabled enables or disables the view and its descendants.
func (v *View) SetEnabled(enabled bool) *View {
	if v.enabled == enabled {
		return v
	}
	v.enabled = enabled
	v.commitFlags.Or(uint32(commitEnabledChanged))
	v.Invalidate()
	return v
}

// IsEnabled reports whether the view is enabled.
func (v *View) IsEnabled() bool { return v != nil && v.enabled }

// SetWindowDrag marks the view as a custom title bar: pressing it starts a
// native window move. A clickable descendant (a window button, for example)
// keeps its own behavior instead of dragging.
func (v *View) SetWindowDrag(enabled bool) *View {
	if v != nil {
		v.windowDrag = enabled
	}
	return v
}

// SetClickable sets whether the view reacts to clicks.
func (v *View) SetClickable(clickable bool) *View {
	v.clickable = clickable
	return v
}

// IsClickable reports whether the view reacts to clicks.
func (v *View) IsClickable() bool { return v != nil && v.clickable }

// SetPointerTransparent excludes v and its descendants from pointer hit
// testing. The view still lays out, draws and contributes accessibility.
func (v *View) SetPointerTransparent(transparent bool) *View {
	if v != nil {
		v.pointerTransparent = transparent
	}
	return v
}

// SetFocusable sets whether Tab can reach the view.
func (v *View) SetFocusable(focusable bool) *View {
	v.focusable = focusable
	if !focusable && v.root != nil && v.root.focus == v {
		v.root.setFocus(nil, false)
	}
	return v
}

// IsFocusable reports whether Tab can reach the view.
func (v *View) IsFocusable() bool { return v != nil && v.focusable }

// SetMinimumWidth sets the smallest full width in DIPs.
func (v *View) SetMinimumWidth(dp float32) *View {
	v.minWidth = max(dp, 0)
	v.minWidthLength = Length{}
	v.RequestLayout()
	return v
}

// SetMinimumHeight sets the smallest full height in DIPs.
func (v *View) SetMinimumHeight(dp float32) *View {
	v.minHeight = max(dp, 0)
	v.minHeightLength = Length{}
	v.minHeightSet = true
	v.RequestLayout()
	return v
}

// SetBackgroundColor fills the view's background.
func (v *View) SetBackgroundColor(c Color) *View {
	if len(v.backgroundLayers) == 0 &&
		v.startAutoSurfaceTransition(autoSurfaceChanges{
			background: true,
			value:      autoSurfaceTarget{background: c},
		}) {
		return v
	}
	v.bg = c
	v.bgSet = true
	v.backgroundLayers = nil
	v.hasFaces = false
	v.Invalidate()
	return v
}

// SetBorder draws a border inside the view's edge.
func (v *View) SetBorder(width float32, c Color) *View {
	if v.boxBorder == nil && !v.borderDashed &&
		v.startAutoSurfaceTransition(autoSurfaceChanges{
			borderWidth: true,
			borderColor: true,
			value: autoSurfaceTarget{
				borderWidth: width, borderColor: c,
			},
		}) {
		return v
	}
	v.borderWidth = width
	v.borderColor = c
	v.borderSet = true
	v.boxBorder = nil
	v.borderDashed = false
	v.borderDash = 0
	v.borderGap = 0
	v.Invalidate()
	return v
}

// SetDashedBorder draws a dashed border inside the view's edge.
// Dash and gap are specified in DIPs.
func (v *View) SetDashedBorder(width, dash, gap float32, c Color) *View {
	v.borderWidth = width
	v.borderColor = c
	v.borderSet = true
	v.borderDashed = true
	v.borderDash = max(dash, 1)
	v.borderGap = max(gap, 1)
	v.Invalidate()
	return v
}

// SetRadius rounds the background and border.
func (v *View) SetRadius(dp float32) *View {
	if !v.cornerRadiiSet &&
		v.startAutoSurfaceTransition(autoSurfaceChanges{
			radius: true,
			value:  autoSurfaceTarget{radius: dp},
		}) {
		return v
	}
	v.radius = dp
	v.radiusSet = true
	v.cornerRadiiSet = false
	v.Invalidate()
	return v
}

// SetTextColor sets the text color; descendants inherit it.
func (v *View) SetTextColor(c Color) *View {
	if v.startAutoSurfaceTransition(autoSurfaceChanges{
		textColor: true,
		value:     autoSurfaceTarget{textColor: c},
	}) {
		return v
	}
	v.textColor = c
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.Invalidate()
	return v
}

// SetTextSize sets the text size in DIPs; descendants inherit it.
func (v *View) SetTextSize(dp float32) *View {
	v.fontSize = dp
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetBold sets bold text; descendants inherit it.
func (v *View) SetBold(bold bool) *View {
	v.bold = bold
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetContentDescription names the view for assistive technology.
func (v *View) SetContentDescription(s string) *View {
	v.label = s
	v.contentDescription = s
	return v
}

// SetTooltip shows text after the pointer rests over the view. The optional
// delay defaults to 600ms.
func (v *View) SetTooltip(text string, delay ...time.Duration) *View {
	if v == nil {
		return nil
	}
	v.tooltip = text
	v.tooltipDelay = 0
	if len(delay) > 0 && delay[0] > 0 {
		v.tooltipDelay = delay[0]
	}
	return v
}

// Tooltip returns the configured tooltip text.
func (v *View) Tooltip() string {
	if v == nil {
		return ""
	}
	return v.tooltip
}

// Disabled is a chain helper for SetEnabled(!d).
func (v *View) Disabled(d bool) *View { return v.SetEnabled(!d) }
