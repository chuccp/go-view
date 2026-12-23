package view

// responsiveViewSnapshot captures the retained View configuration that
// container rules are allowed to replace. Runtime identity, children, focus,
// animations and widget-owned content are intentionally excluded so returning
// to the default rule never recreates or replaces a View.
type responsiveViewSnapshot struct {
	lp LayoutParams

	visibility Visibility
	enabled    bool
	clickable  bool
	focusable  bool

	padding         Insets
	minWidth        float32
	minHeight       float32
	minHeightSet    bool
	minWidthLength  Length
	minHeightLength Length
	maxWidth        float32
	maxHeight       float32
	maxWidthLength  Length
	maxHeightLength Length
	aspectRatio     float32
	visualOverflow  Insets
	overflowX       OverflowMode
	overflowY       OverflowMode
	clipPath        *Path
	clipRounded     bool
	clipRadii       CornerRadii
	contentFilters  []Filter
	backdropFilters []Filter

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
	faces                [3]Color

	translationX float32
	translationY float32
	transform    ViewTransform
}

func (v *View) captureContainerRuleSnapshot() *responsiveViewSnapshot {
	if v == nil {
		return nil
	}
	snapshot := &responsiveViewSnapshot{
		lp:                   v.lp.clone(),
		visibility:           v.visibility,
		enabled:              v.enabled,
		clickable:            v.clickable,
		focusable:            v.focusable,
		padding:              v.padding,
		minWidth:             v.minWidth,
		minHeight:            v.minHeight,
		minHeightSet:         v.minHeightSet,
		minWidthLength:       v.minWidthLength,
		minHeightLength:      v.minHeightLength,
		maxWidth:             v.maxWidth,
		maxHeight:            v.maxHeight,
		maxWidthLength:       v.maxWidthLength,
		maxHeightLength:      v.maxHeightLength,
		aspectRatio:          v.aspectRatio,
		visualOverflow:       v.visualOverflow,
		overflowX:            v.overflowX,
		overflowY:            v.overflowY,
		clipRounded:          v.clipRounded,
		clipRadii:            v.clipRadii,
		contentFilters:       cloneFilters(v.contentFilters),
		backdropFilters:      cloneFilters(v.backdropFilters),
		bg:                   v.bg,
		bgSet:                v.bgSet,
		backgroundLayers:     cloneBackgroundLayers(v.backgroundLayers),
		borderWidth:          v.borderWidth,
		borderColor:          v.borderColor,
		borderSet:            v.borderSet,
		borderDashed:         v.borderDashed,
		borderDash:           v.borderDash,
		borderGap:            v.borderGap,
		boxBorder:            cloneBoxBorder(v.boxBorder),
		shadows:              append([]Shadow(nil), v.shadows...),
		radius:               v.radius,
		radiusSet:            v.radiusSet,
		cornerRadii:          v.cornerRadii,
		cornerRadiiSet:       v.cornerRadiiSet,
		textColor:            v.textColor,
		textRole:             v.textRole,
		fontSize:             v.fontSize,
		bold:                 v.bold,
		fontWeight:           v.fontWeight,
		fontFamily:           v.fontFamily,
		fontFamilies:         v.fontFamilies,
		italic:               v.italic,
		underline:            v.underline,
		strikeThrough:        v.strikeThrough,
		lineHeight:           v.lineHeight,
		lineHeightMultiplier: v.lineHeightMultiplier,
		letterSpacing:        v.letterSpacing,
		textAlign:            v.textAlign,
		faces:                v.faces,
		translationX:         v.translationX,
		translationY:         v.translationY,
		transform:            v.transform,
	}
	if v.clipPath != nil {
		snapshot.clipPath = v.clipPath.Clone()
	}
	return snapshot
}

func (v *View) restoreContainerRuleSnapshot() {
	if v == nil || v.containerRuleSnapshot == nil {
		return
	}
	snapshot := v.containerRuleSnapshot
	v.lp = snapshot.lp.clone()
	v.visibility = snapshot.visibility
	v.enabled = snapshot.enabled
	v.clickable = snapshot.clickable
	v.focusable = snapshot.focusable
	v.padding = snapshot.padding
	v.minWidth = snapshot.minWidth
	v.minHeight = snapshot.minHeight
	v.minHeightSet = snapshot.minHeightSet
	v.minWidthLength = snapshot.minWidthLength
	v.minHeightLength = snapshot.minHeightLength
	v.maxWidth = snapshot.maxWidth
	v.maxHeight = snapshot.maxHeight
	v.maxWidthLength = snapshot.maxWidthLength
	v.maxHeightLength = snapshot.maxHeightLength
	v.aspectRatio = snapshot.aspectRatio
	v.visualOverflow = snapshot.visualOverflow
	v.overflowX = snapshot.overflowX
	v.overflowY = snapshot.overflowY
	if snapshot.clipPath == nil {
		v.clipPath = nil
	} else {
		v.clipPath = snapshot.clipPath.Clone()
	}
	v.clipRounded = snapshot.clipRounded
	v.clipRadii = snapshot.clipRadii
	v.contentFilters = cloneFilters(snapshot.contentFilters)
	v.backdropFilters = cloneFilters(snapshot.backdropFilters)
	v.bg = snapshot.bg
	v.bgSet = snapshot.bgSet
	v.backgroundLayers = cloneBackgroundLayers(snapshot.backgroundLayers)
	v.borderWidth = snapshot.borderWidth
	v.borderColor = snapshot.borderColor
	v.borderSet = snapshot.borderSet
	v.borderDashed = snapshot.borderDashed
	v.borderDash = snapshot.borderDash
	v.borderGap = snapshot.borderGap
	v.boxBorder = cloneBoxBorder(snapshot.boxBorder)
	v.shadows = append([]Shadow(nil), snapshot.shadows...)
	v.radius = snapshot.radius
	v.radiusSet = snapshot.radiusSet
	v.cornerRadii = snapshot.cornerRadii
	v.cornerRadiiSet = snapshot.cornerRadiiSet
	v.textColor = snapshot.textColor
	v.textRole = snapshot.textRole
	v.fontSize = snapshot.fontSize
	v.bold = snapshot.bold
	v.fontWeight = snapshot.fontWeight
	v.fontFamily = snapshot.fontFamily
	v.fontFamilies = snapshot.fontFamilies
	v.italic = snapshot.italic
	v.underline = snapshot.underline
	v.strikeThrough = snapshot.strikeThrough
	v.lineHeight = snapshot.lineHeight
	v.lineHeightMultiplier = snapshot.lineHeightMultiplier
	v.letterSpacing = snapshot.letterSpacing
	v.textAlign = snapshot.textAlign
	v.faces = snapshot.faces
	v.translationX = snapshot.translationX
	v.translationY = snapshot.translationY
	v.transform = snapshot.transform
	v.layerChildren = nil
	v.arrangedChildren = nil
	v.measured = false
}

func cloneBackgroundLayers(
	layers []BackgroundLayer,
) []BackgroundLayer {
	if len(layers) == 0 {
		return nil
	}
	result := make([]BackgroundLayer, len(layers))
	for index, layer := range layers {
		result[index] = cloneBackgroundLayer(layer)
	}
	return result
}

func cloneBoxBorder(border *BoxBorder) *BoxBorder {
	if border == nil {
		return nil
	}
	cloned := *border
	return &cloned
}
