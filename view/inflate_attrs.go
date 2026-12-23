package view

import (
	"strconv"
	"strings"
	"time"
)

type inflateAttrState struct {
	lp                                                               LayoutParams
	margin, padding                                                  Insets
	hasMargin, hasPadding                                            bool
	marginLeft, marginTop, marginRight, marginBottom                 float32
	hasMarginLeft, hasMarginTop, hasMarginRight, hasMarginBottom     bool
	paddingLeft, paddingTop, paddingRight, paddingBottom             float32
	hasPaddingLeft, hasPaddingTop, hasPaddingRight, hasPaddingBottom bool
	spinnerSelection                                                 int
	hasSpinnerSelection                                              bool
	comboSelection                                                   int
	hasComboSelection                                                bool
	selectedTab                                                      int
	hasSelectedTab                                                   bool
}

func (inf *inflater) applyAttrs(view *View, kind viewKind, n *xmlNode) error {
	state := inflateAttrState{lp: view.lp}
	for _, attr := range n.attrs {
		if err := inf.validateDeclaredAttr(n, attr.name); err != nil {
			return err
		}
		value := strings.TrimSpace(attr.value)
		if isEventXMLAttribute(attr.name) {
			continue
		}
		if kind == kindCustom && !isUniversalXMLAttribute(attr.name) {
			if err := inf.setCustomAttribute(view, n, attr); err != nil {
				return err
			}
			continue
		}
		handled, err := inf.applyLayoutAttr(&state, view, n, attr.name, value)
		if err != nil {
			return err
		}
		if !handled {
			handled, err = inf.applyVisualAttr(view, n, attr.name, value)
		}
		if err != nil {
			return err
		}
		if !handled {
			handled, err = inf.applyTextAttr(view, kind, n, attr.name, value)
		}
		if err != nil {
			return err
		}
		if !handled {
			handled, err = inf.applyWidgetAttr(&state, view, kind, n, attr.name, value)
		}
		if err != nil {
			return err
		}
		if !handled {
			return n.errorf("unknown attribute %q on <%s>", attr.name, n.tag)
		}
	}
	if state.hasMargin {
		state.lp.Margins = state.margin
	}
	if state.hasMarginLeft {
		state.lp.Margins.Left = state.marginLeft
	}
	if state.hasMarginTop {
		state.lp.Margins.Top = state.marginTop
	}
	if state.hasMarginRight {
		state.lp.Margins.Right = state.marginRight
	}
	if state.hasMarginBottom {
		state.lp.Margins.Bottom = state.marginBottom
	}
	if state.hasPaddingLeft {
		state.padding.Left = state.paddingLeft
	}
	if state.hasPaddingTop {
		state.padding.Top = state.paddingTop
	}
	if state.hasPaddingRight {
		state.padding.Right = state.paddingRight
	}
	if state.hasPaddingBottom {
		state.padding.Bottom = state.paddingBottom
	}
	if state.hasPadding || state.hasPaddingLeft || state.hasPaddingTop || state.hasPaddingRight || state.hasPaddingBottom {
		view.SetPadding(state.padding.Left, state.padding.Top, state.padding.Right, state.padding.Bottom)
	}
	if kind == kindSpinner && state.hasSpinnerSelection {
		view.content.(*Spinner).SetSelection(state.spinnerSelection)
	}
	if (kind == kindCombo || kind == kindAutocomplete) && state.hasComboSelection {
		inflatedCombo(view).SetSelectedIndex(state.comboSelection)
	}
	if kind == kindTab && state.hasSelectedTab {
		view.content.(*TabView).pendingSelection = state.selectedTab
	}
	view.lp = state.lp
	return nil
}

func (inf *inflater) validateDeclaredAttr(n *xmlNode, name string) error {
	if inf == nil || inf.res == nil || len(inf.res.attributes) == 0 || name == "style" {
		return nil
	}
	if _, ok := inf.res.attributes[name]; !ok {
		if isBuiltinAttributeName(name) {
			return nil
		}
		return n.errorf("attribute %q is not declared in attrs.xml", name)
	}
	return nil
}

func inflatedTextView(v *View) *TextView {
	if v == nil {
		return nil
	}
	switch content := v.content.(type) {
	case *TextView:
		return content
	case *Button:
		return content.TextView
	default:
		return nil
	}
}

func isBuiltinAttributeName(name string) bool {
	if strings.HasPrefix(name, "layout_") || strings.HasPrefix(name, "state_") || strings.HasPrefix(name, "on") {
		return true
	}
	switch name {
	case "id", "visibility", "enabled", "clickable", "focusable", "contentDescription", "tooltip",
		"orientation", "gravity", "gap", "background", "foreground", "text", "textColor", "textSize",
		"gridDense", "gridAreas", "gridParentColumns",
		"surface",
		"filter", "backdropFilter",
		"bold", "fontWeight", "fontFamily", "italic", "underline", "strikeThrough", "lineHeight", "lineHeightMultiplier",
		"letterSpacing", "textWrap", "whitespaceMode", "textOverflow", "maxLines", "textTransform",
		"textVerticalAlign", "textShadow",
		"textAppearance", "padding",
		"overflowX", "overflowY", "clipRadius",
		"blendMode", "skewX", "skewY", "rotateX", "rotateY", "perspective",
		"maskPath", "maskLuminance", "maskInvert", "maskOpacity", "shader",
		"scrollAxes", "scrollStep", "scrollPan", "scrollInertia", "scrollDeceleration",
		"scrollFlingMin", "scrollFlingMax", "scrollSettle", "scrollSnapInterval",
		"scrollSnapX", "scrollSnapY",
		"paddingLeft", "paddingTop", "paddingRight", "paddingBottom", "minWidth", "minHeight",
		"maxWidth", "maxHeight", "aspectRatio",
		"radius", "elevation", "borderWidth", "borderColor", "icon", "hint", "alpha",
		"translationX", "translationY", "scaleX", "scaleY", "rotation", "transformOrigin",
		"stateListAnimator", "animateLayoutChanges", "layoutTransition", "transitionName",
		"containerRules", "constraintArea",
		"windowAnimationStyle", "dialogAnimationStyle", "layoutAnimationStyle",
		"windowEnterAnimation", "windowExitAnimation", "dialogEnterAnimation", "dialogExitAnimation",
		"label", "min", "max", "step", "value", "checked", "items", "selection", "closable",
		"language", "lineNumbers", "tabSize", "readOnly", "highlightCurrentLine", "scaleType",
		"src", "columns", "selectedTab", "multiline", "minLines", "lineSpacing", "password":
		return true
	}
	return false
}

func (inf *inflater) applyLayoutAttr(state *inflateAttrState, view *View, n *xmlNode, name, value string) (bool, error) {
	if handled, err := inf.applySizeAttr(state, view, n, name, value); handled || err != nil {
		return handled, err
	}
	return inf.applyBoxAttr(state, view, n, name, value)
}

func (inf *inflater) applySizeAttr(state *inflateAttrState, view *View, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "id":
		if err := inf.setID(view, value, n); err != nil {
			return false, err
		}
	case "layout_width":
		size, length, err := inf.layoutLength(value)
		if err != nil {
			return false, n.errorf("layout_width: %v", err)
		}
		state.lp.Width = size
		state.lp.WidthLength = length
	case "layout_height":
		size, length, err := inf.layoutLength(value)
		if err != nil {
			return false, n.errorf("layout_height: %v", err)
		}
		state.lp.Height = size
		state.lp.HeightLength = length
	case "minWidth":
		size, length, err := inf.dimensionValue(value)
		if err != nil {
			return false, n.errorf("minWidth: %v", err)
		}
		if length.isSet() {
			view.SetMinimumWidthLength(length)
		} else {
			view.SetMinimumWidth(size)
		}
	case "minHeight":
		size, length, err := inf.dimensionValue(value)
		if err != nil {
			return false, n.errorf("minHeight: %v", err)
		}
		if length.isSet() {
			view.SetMinimumHeightLength(length)
		} else {
			view.SetMinimumHeight(size)
		}
	case "maxWidth":
		size, length, err := inf.dimensionValue(value)
		if err != nil {
			return false, n.errorf("maxWidth: %v", err)
		}
		if length.isSet() {
			view.SetMaximumWidthLength(length)
		} else {
			view.SetMaximumWidth(size)
		}
	case "maxHeight":
		size, length, err := inf.dimensionValue(value)
		if err != nil {
			return false, n.errorf("maxHeight: %v", err)
		}
		if length.isSet() {
			view.SetMaximumHeightLength(length)
		} else {
			view.SetMaximumHeight(size)
		}
	case "aspectRatio":
		ratio, err := parsePositiveRatio(value)
		if err != nil {
			return false, n.errorf("aspectRatio: %v", err)
		}
		view.SetAspectRatio(ratio)
	case "layout_weight":
		weight, err := parseNonNegativeFloat(value)
		if err != nil {
			return false, n.errorf("layout_weight: %v", err)
		}
		state.lp.Weight = weight
	case "layout_gravity":
		g, err := parseGravity(value)
		if err != nil {
			return false, n.errorf("layout_gravity: %v", err)
		}
		state.lp.Gravity = g
	case "layout_flexGrow":
		grow, err := parseNonNegativeFloat(value)
		if err != nil {
			return false, n.errorf("layout_flexGrow: %v", err)
		}
		if state.lp.Flex == nil {
			state.lp.Flex = &FlexItem{Shrink: 1, Basis: FlexBasisAuto}
		}
		state.lp.Flex.Grow = grow
	case "layout_flexShrink":
		shrink, err := parseNonNegativeFloat(value)
		if err != nil {
			return false, n.errorf("layout_flexShrink: %v", err)
		}
		if state.lp.Flex == nil {
			state.lp.Flex = &FlexItem{Shrink: 1, Basis: FlexBasisAuto}
		}
		state.lp.Flex.Shrink = shrink
	case "layout_flexBasis":
		if state.lp.Flex == nil {
			state.lp.Flex = &FlexItem{Shrink: 1, Basis: FlexBasisAuto}
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "auto", "wrap_content", "wrap-content":
			state.lp.Flex.Basis = FlexBasisAuto
			state.lp.Flex.BasisLength = Length{}
		case "match_parent", "match-parent":
			state.lp.Flex.Basis = MatchParent
			state.lp.Flex.BasisLength = Length{}
		default:
			basis, length, err := inf.dimensionValue(value)
			if err != nil {
				return false, n.errorf("layout_flexBasis: %v", err)
			}
			if length.isSet() {
				state.lp.Flex.Basis = FlexBasisAuto
				state.lp.Flex.BasisLength = length
			} else {
				state.lp.Flex.Basis = basis
				state.lp.Flex.BasisLength = Length{}
			}
		}
	case "layout_alignSelf":
		align, err := parseAlignSelf(value)
		if err != nil {
			return false, n.errorf("layout_alignSelf: %v", err)
		}
		if state.lp.Flex == nil {
			state.lp.Flex = &FlexItem{Shrink: 1, Basis: FlexBasisAuto}
		}
		state.lp.Flex.AlignSelf = align
	case "layout_position":
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "flow", "normal":
			state.lp.Position = PositionFlow
		case "independent":
			state.lp.Position = PositionIndependent
		case "window":
			state.lp.Position = PositionWindow
		case "scroll_clamped", "scroll-clamped", "clamped":
			state.lp.Position = PositionScrollClamped
		default:
			return false, n.errorf("layout_position: unknown positioning mode %q", value)
		}
	case "layout_left", "layout_top", "layout_right", "layout_bottom":
		_, length, err := inf.dimensionValue(value)
		if err != nil {
			return false, n.errorf("%s: %v", name, err)
		}
		if !length.isSet() {
			size, dimErr := inf.dimen(value)
			if dimErr != nil {
				return false, n.errorf("%s: %v", name, dimErr)
			}
			length = DIP(size)
		}
		switch name {
		case "layout_left":
			state.lp.PositionOffsets.Left = length
		case "layout_top":
			state.lp.PositionOffsets.Top = length
		case "layout_right":
			state.lp.PositionOffsets.Right = length
		case "layout_bottom":
			state.lp.PositionOffsets.Bottom = length
		}
	case "layout_layer":
		order, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return false, n.errorf("layout_layer: expected an integer")
		}
		state.lp.LayerOrder = order
	case "layout_order":
		order, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return false, n.errorf("layout_order: expected an integer")
		}
		state.lp.ArrangementOrder = order
	case "layout_positionArea":
		area, err := parseBool(value)
		if err != nil {
			return false, n.errorf("layout_positionArea: %v", err)
		}
		state.lp.PositionArea = area
	case "layout_gridRow", "layout_gridColumn", "layout_gridRowSpan", "layout_gridColumnSpan":
		number, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || number < 0 {
			return false, n.errorf("%s: expected a non-negative integer", name)
		}
		if state.lp.Grid == nil {
			state.lp.Grid = &GridItem{}
		}
		switch name {
		case "layout_gridRow":
			state.lp.Grid.Row = number
		case "layout_gridColumn":
			state.lp.Grid.Column = number
		case "layout_gridRowSpan":
			state.lp.Grid.RowSpan = number
		case "layout_gridColumnSpan":
			state.lp.Grid.ColumnSpan = number
		}
	case "layout_gridArea":
		area := strings.TrimSpace(value)
		if area == "" {
			return false, n.errorf("layout_gridArea: expected a non-empty area name")
		}
		if state.lp.Grid == nil {
			state.lp.Grid = &GridItem{}
		}
		state.lp.Grid.Area = area
		state.lp.Grid.Row = 0
		state.lp.Grid.Column = 0
		state.lp.Grid.RowSpan = 0
		state.lp.Grid.ColumnSpan = 0
	case "layout_flex":
		item, err := inf.flexShorthand(value)
		if err != nil {
			return false, n.errorf("layout_flex: %v", err)
		}
		state.lp.Flex = &item
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyBoxAttr(state *inflateAttrState, view *View, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "layout_margin":
		in, err := inf.insets(value)
		if err != nil {
			return false, n.errorf("layout_margin: %v", err)
		}
		state.margin, state.hasMargin = in, true
	case "layout_marginLeft":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("layout_marginLeft: %v", err)
		}
		state.marginLeft, state.hasMarginLeft = v, true
	case "layout_marginTop":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("layout_marginTop: %v", err)
		}
		state.marginTop, state.hasMarginTop = v, true
	case "layout_marginRight":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("layout_marginRight: %v", err)
		}
		state.marginRight, state.hasMarginRight = v, true
	case "layout_marginBottom":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("layout_marginBottom: %v", err)
		}
		state.marginBottom, state.hasMarginBottom = v, true
	case "padding":
		in, err := inf.insets(value)
		if err != nil {
			return false, n.errorf("padding: %v", err)
		}
		state.padding, state.hasPadding = in, true
	case "paddingLeft":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("paddingLeft: %v", err)
		}
		state.paddingLeft, state.hasPaddingLeft = v, true
	case "paddingTop":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("paddingTop: %v", err)
		}
		state.paddingTop, state.hasPaddingTop = v, true
	case "paddingRight":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("paddingRight: %v", err)
		}
		state.paddingRight, state.hasPaddingRight = v, true
	case "paddingBottom":
		v, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("paddingBottom: %v", err)
		}
		state.paddingBottom, state.hasPaddingBottom = v, true
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyVisualAttr(view *View, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "background":
		if typ, name, ok := parseRef(value); ok && typ == "background" {
			layers, exists := inf.res.Background(name)
			if !exists {
				return false, n.errorf("background: resource %q not found", name)
			}
			view.SetBackgroundLayers(layers...)
			break
		}
		c, err := inf.color(value)
		if err != nil {
			return false, n.errorf("background: %v", err)
		}
		view.SetBackgroundColor(c)
	case "surface":
		typ, name, ok := parseRef(strings.TrimSpace(value))
		if !ok || typ != "surface" {
			return false, n.errorf("surface: expected @surface/name, got %q", value)
		}
		surface, exists := inf.res.Surface(name)
		if !exists {
			return false, n.errorf("surface: resource %q not found", name)
		}
		if len(surface.Background) > 0 {
			view.SetBackgroundLayers(surface.Background...)
		}
		if surface.CornerRadiiSet {
			view.SetCornerRadii(surface.CornerRadii)
		}
		if surface.Border != nil {
			view.SetBoxBorder(surface.Border)
		}
		if len(surface.Shadows) > 0 {
			view.SetShadows(surface.Shadows...)
		}
		if len(surface.ContentFilters) > 0 {
			view.SetFilters(surface.ContentFilters...)
		}
		if len(surface.BackdropFilters) > 0 {
			view.SetBackdropFilters(surface.BackdropFilters...)
		}
	case "filter", "backdropFilter":
		operations, err := inf.filterOperations(value)
		if err != nil {
			return false, n.errorf("%s: %v", name, err)
		}
		if name == "filter" {
			view.SetFilters(operations...)
		} else {
			view.SetBackdropFilters(operations...)
		}
	case "visibility":
		vis, err := parseVisibility(value)
		if err != nil {
			return false, n.errorf("visibility: %v", err)
		}
		view.SetVisibility(vis)
	case "enabled":
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("enabled: %v", err)
		}
		view.SetEnabled(b)
	case "clickable":
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("clickable: %v", err)
		}
		view.SetClickable(b)
	case "focusable":
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("focusable: %v", err)
		}
		view.SetFocusable(b)
	case "contentDescription":
		s, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("contentDescription: %v", err)
		}
		view.SetContentDescription(s)
	case "tooltip":
		s, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("tooltip: %v", err)
		}
		view.SetTooltip(s)
	case "radius":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("radius: %v", err)
		}
		view.SetRadius(d)
	case "alpha":
		f, err := parseFloat(value)
		if err != nil || f < 0 || f > 1 {
			return false, n.errorf("alpha: expected a value from 0 to 1, got %q", value)
		}
		view.SetAlpha(f)
	case "overflowX", "overflowY":
		mode := OverflowHidden
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "hidden", "clip":
			mode = OverflowHidden
		case "visible", "show":
			mode = OverflowVisible
		default:
			return false, n.errorf("%s: expected hidden or visible", name)
		}
		if name == "overflowX" {
			view.SetOverflowAxes(mode, view.overflowY)
		} else {
			view.SetOverflowAxes(view.overflowX, mode)
		}
	case "clipRadius":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("clipRadius: %v", err)
		}
		view.SetClipRadius(d)
	case "blendMode":
		mode, err := ParseBlendMode(value)
		if err != nil {
			return false, n.errorf("blendMode: %v", err)
		}
		view.SetBlendMode(mode)
	case "skewX":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("skewX: %v", err)
		}
		view.SetSkewX(f)
	case "skewY":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("skewY: %v", err)
		}
		view.SetSkewY(f)
	case "rotateX":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("rotateX: %v", err)
		}
		view.SetRotateX(f)
	case "rotateY":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("rotateY: %v", err)
		}
		view.SetRotateY(f)
	case "perspective":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("perspective: %v", err)
		}
		view.SetPerspective(d)
	case "maskPath":
		mask := view.Mask()
		if mask == nil {
			mask = &ViewMask{}
		}
		mask.Path = parseSVGPathData(strings.TrimSpace(value))
		view.SetMask(mask)
	case "maskLuminance":
		img, err := inf.image(value)
		if err != nil {
			return false, n.errorf("maskLuminance: %v", err)
		}
		mask := view.Mask()
		if mask == nil {
			mask = &ViewMask{}
		}
		mask.Luminance = img
		view.SetMask(mask)
	case "maskInvert":
		invert, err := parseBool(value)
		if err != nil {
			return false, n.errorf("maskInvert: %v", err)
		}
		mask := view.Mask()
		if mask == nil {
			mask = &ViewMask{}
		}
		mask.Invert = invert
		view.SetMask(mask)
	case "maskOpacity":
		opacity, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("maskOpacity: %v", err)
		}
		mask := view.Mask()
		if mask == nil {
			mask = &ViewMask{}
		}
		mask.Opacity = clampUnit(opacity)
		view.SetMask(mask)
	case "shader":
		shader, err := parseCustomShaderAttr(value)
		if err != nil {
			return false, n.errorf("shader: %v", err)
		}
		view.SetShader(&shader)
	case "translationX":
		d, err := inf.signedDimen(value)
		if err != nil {
			return false, n.errorf("translationX: %v", err)
		}
		_, y := view.Translation()
		view.SetTranslation(d, y)
	case "translationY":
		d, err := inf.signedDimen(value)
		if err != nil {
			return false, n.errorf("translationY: %v", err)
		}
		x, _ := view.Translation()
		view.SetTranslation(x, d)
	case "scaleX":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("scaleX: %v", err)
		}
		t := view.Transform()
		view.SetScale(f, t.ScaleY)
	case "scaleY":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("scaleY: %v", err)
		}
		t := view.Transform()
		view.SetScale(t.ScaleX, f)
	case "rotation":
		f, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("rotation: %v", err)
		}
		view.SetRotation(f)
	case "transformOrigin":
		x, y, err := parseTransformOrigin(value)
		if err != nil {
			return false, n.errorf("transformOrigin: %v", err)
		}
		view.SetTransformOrigin(x, y)
	case "elevation":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("elevation: %v", err)
		}
		t := view.Transform()
		t.Elevation = d
		view.SetTransform(t)
	case "stateListAnimator":
		typ, name, ok := parseRef(strings.TrimSpace(value))
		if !ok || typ != "animator" {
			return false, n.errorf("stateListAnimator: expected @animator/name")
		}
		animator, err := inf.res.LoadStateListAnimatorFor(inf.ctx, name)
		if err != nil {
			return false, n.errorf("stateListAnimator: %v", err)
		}
		view.SetStateListAnimator(animator)
	case "animateLayoutChanges":
		enabled, err := parseBool(value)
		if err != nil {
			return false, n.errorf("animateLayoutChanges: %v", err)
		}
		view.SetAnimateLayoutChanges(enabled)
	case "layoutTransition":
		typ, name, ok := parseRef(strings.TrimSpace(value))
		if !ok || typ != "animator" {
			return false, n.errorf("layoutTransition: expected @animator/name")
		}
		transition, err := inf.res.LoadLayoutTransitionFor(inf.ctx, name)
		if err != nil {
			return false, n.errorf("layoutTransition: %v", err)
		}
		view.SetLayoutTransition(transition)
	case "containerRules":
		typ, name, ok := parseRef(strings.TrimSpace(value))
		if !ok || typ != "responsive" {
			return false, n.errorf(
				"containerRules: expected @responsive/name",
			)
		}
		if inf.res == nil {
			return false, n.errorf("containerRules requires configured Resources")
		}
		rules, err := inf.res.ContainerResponsiveRuleSet(name)
		if err != nil {
			return false, n.errorf("containerRules: %v", err)
		}
		view.SetContainerResponsiveRules(rules)
	case "constraintArea":
		enabled, err := parseBool(value)
		if err != nil {
			return false, n.errorf("constraintArea: %v", err)
		}
		view.SetConstraintArea(enabled)
	case "borderWidth":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("borderWidth: %v", err)
		}
		view.borderWidth = d
		view.borderSet = true
	case "borderColor":
		c, err := inf.color(value)
		if err != nil {
			return false, n.errorf("borderColor: %v", err)
		}
		view.SetBorder(view.borderWidth, c)
	case "textColor":
		c, err := inf.color(value)
		if err != nil {
			return false, n.errorf("textColor: %v", err)
		}
		view.SetTextColor(c)
	case "textSize":
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("textSize: %v", err)
		}
		view.SetTextSize(d)
	case "bold":
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("bold: %v", err)
		}
		view.SetBold(b)
	case "fontWeight":
		weight, err := parseFontWeight(value)
		if err != nil {
			return false, n.errorf("fontWeight: %v", err)
		}
		view.SetFontWeight(weight)
	case "fontFamily":
		family, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("fontFamily: %v", err)
		}
		view.SetFontFamily(family)
	case "italic":
		italic, err := parseBool(value)
		if err != nil {
			return false, n.errorf("italic: %v", err)
		}
		view.SetItalic(italic)
	case "underline":
		underline, err := parseBool(value)
		if err != nil {
			return false, n.errorf("underline: %v", err)
		}
		view.SetUnderline(underline)
	case "strikeThrough":
		strike, err := parseBool(value)
		if err != nil {
			return false, n.errorf("strikeThrough: %v", err)
		}
		view.SetStrikeThrough(strike)
	case "lineHeight":
		height, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("lineHeight: %v", err)
		}
		view.SetLineHeight(height)
	case "lineHeightMultiplier":
		multiplier, err := parseFloat(value)
		if err != nil {
			return false, n.errorf("lineHeightMultiplier: %v", err)
		}
		if multiplier <= 0 {
			return false, n.errorf("lineHeightMultiplier: expected a positive number")
		}
		view.SetLineHeightMultiplier(multiplier)
	case "letterSpacing":
		spacing := float32(0)
		var err error
		if strings.HasPrefix(strings.TrimSpace(value), "@") {
			spacing, err = inf.dimen(value)
		} else {
			text := strings.TrimSpace(value)
			text = strings.TrimSuffix(strings.ToLower(text), "dp")
			spacing, err = parseFloat(text)
		}
		if err != nil {
			return false, n.errorf("letterSpacing: %v", err)
		}
		view.SetLetterSpacing(spacing)
	case "textAppearance":
		styleAttrs, err := inf.res.styleAttributesMode(inf.ctx.Theme().Dark, value)
		if err != nil {
			return false, n.errorf("textAppearance: %v", err)
		}
		styleNode := &xmlNode{
			tag: view.GetTag(), attrs: styleAttrs,
			source: n.source, line: n.line, column: n.column,
		}
		if err := inf.applyAttrs(view, kindForView(view), styleNode); err != nil {
			return false, err
		}
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyTextAttr(view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "text":
		s, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("text: %v", err)
		}
		if !setInflatedText(view, kind, s) {
			return false, n.errorf("text is not valid on <%s>", n.tag)
		}
	case "hint":
		if kind != kindEdit && kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("hint is only valid on EditText, ComboBox and Autocomplete")
		}
		s, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("hint: %v", err)
		}
		switch content := view.content.(type) {
		case *EditText:
			content.SetHint(s)
		case *ComboBox:
			content.SetHint(s)
		case *Autocomplete:
			content.SetHint(s)
		}
	case "textWrap":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("textWrap is only valid on text views")
		}
		mode, err := parseTextWrapMode(value)
		if err != nil {
			return false, n.errorf("textWrap: %v", err)
		}
		widget.SetWrapMode(mode)
	case "whitespaceMode":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("whitespaceMode is only valid on text views")
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "preserve":
			widget.SetWhitespaceMode(TextWhitespacePreserve)
		case "normal":
			widget.SetWhitespaceMode(TextWhitespaceNormal)
		default:
			return false, n.errorf("whitespaceMode: unknown mode %q", value)
		}
	case "textOverflow":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("textOverflow is only valid on text views")
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "clip":
			widget.SetTextOverflow(TextOverflowClip)
		case "ellipsis":
			widget.SetTextOverflow(TextOverflowEllipsis)
		default:
			return false, n.errorf("textOverflow: unknown mode %q", value)
		}
	case "maxLines":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("maxLines is only valid on text views")
		}
		lines, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || lines < 0 {
			return false, n.errorf("maxLines: expected a non-negative integer")
		}
		widget.SetMaxLines(lines)
	case "textTransform":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("textTransform is only valid on text views")
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "none":
			widget.SetTextTransform(TextTransformNone)
		case "uppercase":
			widget.SetTextTransform(TextTransformUppercase)
		case "lowercase":
			widget.SetTextTransform(TextTransformLowercase)
		case "title", "capitalize":
			widget.SetTextTransform(TextTransformTitle)
		default:
			return false, n.errorf("textTransform: unknown mode %q", value)
		}
	case "textVerticalAlign":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("textVerticalAlign is only valid on text views")
		}
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "top", "start":
			widget.SetVerticalAlignment(TextVerticalTop)
		case "center", "middle":
			widget.SetVerticalAlignment(TextVerticalCenter)
		case "bottom", "end":
			widget.SetVerticalAlignment(TextVerticalBottom)
		default:
			return false, n.errorf("textVerticalAlign: unknown alignment %q", value)
		}
	case "textShadow":
		widget := inflatedTextView(view)
		if widget == nil {
			return false, n.errorf("textShadow is only valid on text views")
		}
		shadow, err := inf.textShadow(value)
		if err != nil {
			return false, n.errorf("textShadow: %v", err)
		}
		widget.SetTextShadows(shadow)
	case "multiline":
		if kind != kindEdit && kind != kindRichText && kind != kindCode {
			return false, n.errorf("multiline is only valid on editable text controls")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("multiline: %v", err)
		}
		switch content := view.content.(type) {
		case *EditText:
			content.SetMultiline(b)
		case *RichTextEditor:
			content.SetMultiline(b)
		case *CodeEditor:
			content.SetMultiline(b)
		}
	case "minLines":
		if kind != kindEdit && kind != kindRichText && kind != kindCode {
			return false, n.errorf("minLines is only valid on editable text controls")
		}
		lines, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || lines < 1 {
			return false, n.errorf("minLines must be a positive integer")
		}
		switch content := view.content.(type) {
		case *EditText:
			content.SetMinLines(lines)
		case *RichTextEditor:
			content.SetMinLines(lines)
		case *CodeEditor:
			content.SetMinLines(lines)
		}
	case "lineSpacing":
		if kind != kindEdit && kind != kindRichText && kind != kindCode {
			return false, n.errorf("lineSpacing is only valid on editable text controls")
		}
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("lineSpacing: %v", err)
		}
		switch content := view.content.(type) {
		case *EditText:
			content.SetLineSpacing(d)
		case *RichTextEditor:
			content.SetLineSpacing(d)
		case *CodeEditor:
			content.SetLineSpacing(d)
		}
	default:
		return false, nil
	}
	return true, nil
}
func (inf *inflater) applyWidgetAttr(state *inflateAttrState, view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	if handled, err := inf.applyChoiceWidgetAttr(state, view, kind, n, name, value); handled || err != nil {
		return handled, err
	}
	if handled, err := inf.applyEditorWidgetAttr(state, view, kind, n, name, value); handled || err != nil {
		return handled, err
	}
	if handled, err := inf.applyTabWidgetAttr(state, view, kind, n, name, value); handled || err != nil {
		return handled, err
	}
	if handled, err := inf.applyScrollWidgetAttr(view, kind, n, name, value); handled || err != nil {
		return handled, err
	}
	return inf.applyMiscWidgetAttr(state, view, kind, n, name, value)
}

func (inf *inflater) applyScrollWidgetAttr(
	view *View,
	kind viewKind,
	n *xmlNode,
	name, value string,
) (bool, error) {
	if kind != kindScroll {
		switch name {
		case "scrollAxes", "scrollStep", "scrollPan", "scrollInertia", "scrollDeceleration",
			"scrollFlingMin", "scrollFlingMax", "scrollSettle", "scrollSnapInterval",
			"scrollSnapX", "scrollSnapY":
			return false, n.errorf("%s is only valid on ScrollView", name)
		default:
			return false, nil
		}
	}
	scroll := view.content.(*ScrollView)
	switch name {
	case "scrollAxes":
		axes, err := parseScrollAxes(value)
		if err != nil {
			return false, n.errorf("scrollAxes: %v", err)
		}
		scroll.SetScrollAxes(axes)
	case "scrollStep":
		step, err := inf.dimen(value)
		if err != nil || step <= 0 {
			return false, n.errorf("scrollStep: expected a positive dimension")
		}
		scroll.SetScrollStep(step)
	case "scrollPan":
		enabled, err := parseBool(value)
		if err != nil {
			return false, n.errorf("scrollPan: %v", err)
		}
		scroll.SetPanEnabled(enabled)
	case "scrollInertia":
		enabled, err := parseBool(value)
		if err != nil {
			return false, n.errorf("scrollInertia: %v", err)
		}
		physics := scroll.region.Physics()
		physics.Inertia = enabled
		scroll.SetScrollPhysics(physics)
	case "scrollDeceleration":
		value, err := parseFloat(value)
		if err != nil || value <= 0 {
			return false, n.errorf("scrollDeceleration: expected a positive number")
		}
		physics := scroll.region.Physics()
		physics.Deceleration = value
		scroll.SetScrollPhysics(physics)
	case "scrollFlingMin", "scrollFlingMax":
		distance, err := inf.dimen(value)
		if err != nil || distance < 0 {
			return false, n.errorf("%s: expected a non-negative dimension", name)
		}
		physics := scroll.region.Physics()
		if name == "scrollFlingMin" {
			physics.MinFlingVelocity = distance
		} else {
			physics.MaxFlingVelocity = distance
		}
		scroll.SetScrollPhysics(physics)
	case "scrollSettle":
		duration, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil || duration <= 0 {
			return false, n.errorf("scrollSettle: expected a positive duration")
		}
		physics := scroll.region.Physics()
		physics.SettleDuration = duration
		scroll.SetScrollPhysics(physics)
	case "scrollSnapInterval":
		interval, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("scrollSnapInterval: %v", err)
		}
		physics := scroll.region.Physics()
		physics.SnapInterval = interval
		scroll.SetScrollPhysics(physics)
	case "scrollSnapX", "scrollSnapY":
		points, err := inf.dimensionList(value)
		if err != nil {
			return false, n.errorf("%s: %v", name, err)
		}
		physics := scroll.region.Physics()
		if name == "scrollSnapX" {
			physics.SnapPointsX = points
		} else {
			physics.SnapPointsY = points
		}
		scroll.SetScrollPhysics(physics)
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyChoiceWidgetAttr(state *inflateAttrState, view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "checked":
		if kind != kindChoice {
			return false, n.errorf("checked is only valid on CheckBox and RadioButton")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("checked: %v", err)
		}
		switch c := view.content.(type) {
		case *CheckBox:
			c.SetChecked(b)
		case *RadioButton:
			c.SetChecked(b)
		}
	case "items":
		if kind != kindSpinner && kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("items is only valid on Spinner, ComboBox and Autocomplete")
		}
		s, err := inf.stringValue(value)
		if err != nil {
			return false, n.errorf("items: %v", err)
		}
		var items []string
		for _, item := range strings.Split(s, "|") {
			items = append(items, strings.TrimSpace(item))
		}
		switch content := view.content.(type) {
		case *Spinner:
			content.SetItems(items...)
		case *ComboBox:
			content.SetItems(items...)
		case *Autocomplete:
			content.SetItems(items...)
		}
	case "selection":
		if kind != kindSpinner && kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("selection is only valid on Spinner, ComboBox and Autocomplete")
		}
		index, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || index < 0 {
			return false, n.errorf("selection: expected a non-negative integer")
		}
		if kind == kindSpinner {
			state.spinnerSelection, state.hasSpinnerSelection = index, true
		} else {
			state.comboSelection, state.hasComboSelection = index, true
		}
	case "filterOnInput":
		if kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("filterOnInput is only valid on ComboBox and Autocomplete")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("filterOnInput: %v", err)
		}
		inflatedCombo(view).SetFilterOnInput(b)
	case "openOnInput":
		if kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("openOnInput is only valid on ComboBox and Autocomplete")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("openOnInput: %v", err)
		}
		inflatedCombo(view).SetOpenOnInput(b)
	case "caseSensitive":
		if kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("caseSensitive is only valid on ComboBox and Autocomplete")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("caseSensitive: %v", err)
		}
		inflatedCombo(view).SetCaseSensitive(b)
	case "maxVisibleItems":
		if kind != kindCombo && kind != kindAutocomplete {
			return false, n.errorf("maxVisibleItems is only valid on ComboBox and Autocomplete")
		}
		count, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || count < 1 {
			return false, n.errorf("maxVisibleItems must be a positive integer")
		}
		inflatedCombo(view).SetMaxVisibleItems(count)
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyEditorWidgetAttr(state *inflateAttrState, view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "language":
		if kind != kindCode {
			return false, n.errorf("language is only valid on CodeEditor")
		}
		view.content.(*CodeEditor).SetLanguage(value)
	case "lineNumbers":
		if kind != kindCode && kind != kindDiff {
			return false, n.errorf("lineNumbers is only valid on CodeEditor and DiffViewer")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("lineNumbers: %v", err)
		}
		if kind == kindCode {
			view.content.(*CodeEditor).SetLineNumbers(b)
		} else {
			view.content.(*DiffViewer).SetShowLineNumbers(b)
		}
	case "tabSize":
		if kind != kindCode {
			return false, n.errorf("tabSize is only valid on CodeEditor")
		}
		size, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || size < 1 {
			return false, n.errorf("tabSize must be a positive integer")
		}
		view.content.(*CodeEditor).SetTabSize(size)
	case "readOnly":
		if kind != kindCode {
			return false, n.errorf("readOnly is only valid on CodeEditor")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("readOnly: %v", err)
		}
		view.content.(*CodeEditor).SetReadOnly(b)
	case "highlightCurrentLine":
		if kind != kindCode {
			return false, n.errorf("highlightCurrentLine is only valid on CodeEditor")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("highlightCurrentLine: %v", err)
		}
		view.content.(*CodeEditor).SetHighlightCurrentLine(b)
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyTabWidgetAttr(state *inflateAttrState, view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "selectedTab":
		if kind != kindTab {
			return false, n.errorf("selectedTab is only valid on TabView")
		}
		index, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || index < 0 {
			return false, n.errorf("selectedTab: expected a non-negative integer")
		}
		state.selectedTab, state.hasSelectedTab = index, true
	case "closable":
		if kind != kindTab {
			return false, n.errorf("closable is only valid on TabView")
		}
		b, err := parseBool(value)
		if err != nil {
			return false, n.errorf("closable: %v", err)
		}
		view.content.(*TabView).SetTabsClosable(b)
	default:
		return false, nil
	}
	return true, nil
}

func (inf *inflater) applyMiscWidgetAttr(state *inflateAttrState, view *View, kind viewKind, n *xmlNode, name, value string) (bool, error) {
	switch name {
	case "src":
		if kind != kindImage {
			return false, n.errorf("src is only valid on ImageView")
		}
		img, err := inf.image(value)
		if err != nil {
			return false, n.errorf("src: %v", err)
		}
		view.content.(*ImageView).SetImage(img)
	case "scaleType":
		if kind != kindImage {
			return false, n.errorf("scaleType is only valid on ImageView")
		}
		scale, err := parseImageScaleType(value)
		if err != nil {
			return false, n.errorf("scaleType: %v", err)
		}
		view.content.(*ImageView).SetScaleType(scale)
	case "gravity":
		g, err := parseGravity(value)
		if err != nil {
			return false, n.errorf("gravity: %v", err)
		}
		switch kind {
		case kindLinear:
			view.content.(*LinearLayout).SetGravity(g)
		case kindRadioGroup:
			view.content.(*RadioGroup).SetGravity(g)
		case kindFrame:
			view.content.(*FrameLayout).SetGravity(g)
		case kindGrid:
			view.content.(*GridLayout).SetGravity(g)
		case kindText:
			if c, ok := view.content.(interface{ SetGravity(Gravity) *TextView }); ok {
				c.SetGravity(g)
			} else {
				return false, n.errorf("gravity is not valid on <%s>", n.tag)
			}
		default:
			return false, n.errorf("gravity is not valid on <%s>", n.tag)
		}
	case "orientation":
		if kind != kindLinear && kind != kindRadioGroup && kind != kindScroll {
			return false, n.errorf("orientation is only valid on LinearLayout, RadioGroup and ScrollView")
		}
		o, err := parseOrientation(value)
		if err != nil {
			return false, n.errorf("orientation: %v", err)
		}
		switch kind {
		case kindLinear:
			view.content.(*LinearLayout).SetOrientation(o)
		case kindRadioGroup:
			view.content.(*RadioGroup).SetOrientation(o)
		case kindScroll:
			if o == Horizontal {
				view.content.(*ScrollView).SetScrollAxes(ScrollAxisHorizontal)
			} else {
				view.content.(*ScrollView).SetScrollAxes(ScrollAxisVertical)
			}
		}
	case "direction":
		if kind != kindFlex {
			return false, n.errorf("direction is only valid on FlexLayout")
		}
		direction, err := parseFlexDirection(value)
		if err != nil {
			return false, n.errorf("direction: %v", err)
		}
		view.content.(*FlexLayout).SetDirection(direction)
	case "wrap":
		if kind != kindFlex {
			return false, n.errorf("wrap is only valid on FlexLayout")
		}
		wrap, err := parseFlexWrap(value)
		if err != nil {
			return false, n.errorf("wrap: %v", err)
		}
		view.content.(*FlexLayout).SetWrap(wrap)
	case "justify":
		if kind != kindFlex {
			return false, n.errorf("justify is only valid on FlexLayout")
		}
		justify, err := parseJustifyContent(value)
		if err != nil {
			return false, n.errorf("justify: %v", err)
		}
		view.content.(*FlexLayout).SetJustifyContent(justify)
	case "alignItems":
		if kind != kindFlex {
			return false, n.errorf("alignItems is only valid on FlexLayout")
		}
		align, err := parseFlexAlign(value)
		if err != nil {
			return false, n.errorf("alignItems: %v", err)
		}
		view.content.(*FlexLayout).SetAlignItems(align)
	case "alignContent":
		if kind != kindFlex {
			return false, n.errorf("alignContent is only valid on FlexLayout")
		}
		align, err := parseAlignContent(value)
		if err != nil {
			return false, n.errorf("alignContent: %v", err)
		}
		view.content.(*FlexLayout).SetAlignContent(align)
	case "gridDense":
		if kind != kindGrid {
			return false, n.errorf("gridDense is only valid on GridLayout")
		}
		dense, err := parseBool(value)
		if err != nil {
			return false, n.errorf("gridDense: %v", err)
		}
		view.content.(*GridLayout).SetDense(dense)
	case "gridAreas":
		if kind != kindGrid {
			return false, n.errorf("gridAreas is only valid on GridLayout")
		}
		areas, err := parseGridAreas(value)
		if err != nil {
			return false, n.errorf("gridAreas: %v", err)
		}
		grid := view.content.(*GridLayout)
		grid.ClearGridAreas()
		for name, area := range areas {
			grid.SetGridArea(name, area)
		}
	case "gridParentColumns":
		if kind != kindGrid {
			return false, n.errorf("gridParentColumns is only valid on GridLayout")
		}
		parts := strings.Split(value, ",")
		if len(parts) != 2 {
			return false, n.errorf("gridParentColumns: expected start,span")
		}
		start, startErr := strconv.Atoi(strings.TrimSpace(parts[0]))
		span, spanErr := strconv.Atoi(strings.TrimSpace(parts[1]))
		if startErr != nil || spanErr != nil || start < 1 || span < 1 {
			return false, n.errorf(
				"gridParentColumns: start and span must be positive integers",
			)
		}
		view.content.(*GridLayout).SetSharedParentColumns(start, span)
	case "columns":
		if kind != kindGrid {
			return false, n.errorf("columns is only valid on GridLayout")
		}
		tracks, err := inf.gridTracks(value)
		if err != nil {
			return false, n.errorf("columns: %v", err)
		}
		view.content.(*GridLayout).SetColumns(tracks...)
	case "rows":
		if kind != kindGrid {
			return false, n.errorf("rows is only valid on GridLayout")
		}
		tracks, err := inf.gridTracks(value)
		if err != nil {
			return false, n.errorf("rows: %v", err)
		}
		view.content.(*GridLayout).SetRows(tracks...)
	case "gap":
		if kind != kindLinear && kind != kindRadioGroup && kind != kindFlex && kind != kindGrid {
			return false, n.errorf("gap is only valid on layouts")
		}
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("gap: %v", err)
		}
		switch kind {
		case kindLinear:
			view.content.(*LinearLayout).SetGap(d)
		case kindRadioGroup:
			view.content.(*RadioGroup).SetGap(d)
		case kindFlex:
			view.content.(*FlexLayout).SetGap(d)
		case kindGrid:
			view.content.(*GridLayout).SetGap(d)
		}
	case "rowGap":
		if kind != kindFlex && kind != kindGrid {
			return false, n.errorf("rowGap is only valid on FlexLayout and GridLayout")
		}
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("rowGap: %v", err)
		}
		if kind == kindFlex {
			view.content.(*FlexLayout).SetRowGap(d)
		} else {
			view.content.(*GridLayout).SetRowGap(d)
		}
	case "columnGap":
		if kind != kindFlex && kind != kindGrid {
			return false, n.errorf("columnGap is only valid on FlexLayout and GridLayout")
		}
		d, err := inf.dimen(value)
		if err != nil {
			return false, n.errorf("columnGap: %v", err)
		}
		if kind == kindFlex {
			view.content.(*FlexLayout).SetColumnGap(d)
		} else {
			view.content.(*GridLayout).SetColumnGap(d)
		}
	default:
		return false, nil
	}
	return true, nil
}
