package view

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ApplyConfig applies one normalized declarative configuration. Layout
// attributes are provided only through config.Layout.
func (v *View) ApplyConfig(config ViewConfig) error {
	if v == nil {
		return errors.New("view: nil view")
	}
	v.configApplied = true
	for name := range config.Attributes {
		if strings.HasPrefix(name, "layout_") {
			return fmt.Errorf("view: attribute %q belongs in ViewConfig.Layout", name)
		}
		if isEventXMLAttribute(name) {
			return fmt.Errorf("view: event attribute %q belongs in ViewConfig.Events", name)
		}
	}

	var attrs []xmlAttr
	styleRef := config.Style
	if styleRef == "" && v.Resources() != nil {
		if provider, ok := v.Context().(ThemeStyleProvider); ok {
			defaultAttrs, resolved, err := v.Resources().defaultStyleFor(v.GetTag(), provider.ThemeStyleName(), v.Theme().Dark)
			if err != nil {
				return err
			}
			attrs = append(attrs, defaultAttrs...)
			styleRef = resolved
		}
	}
	if styleRef != "" && len(attrs) == 0 {
		if v.Resources() == nil {
			return fmt.Errorf("view: style %q requires configured Resources", styleRef)
		}
		styleAttrs, err := v.Resources().styleAttributesMode(v.Theme().Dark, styleRef)
		if err != nil {
			return err
		}
		attrs = append(attrs, styleAttrs...)
	}
	keys := make([]string, 0, len(config.Attributes))
	for name := range config.Attributes {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		attrs = append(attrs, xmlAttr{name: name, value: config.Attributes[name]})
	}
	inf := &inflater{
		res: v.Resources(),
		ctx: v.Context(),
		ids: make(map[int]string),
	}
	expanded, err := inf.expandTextAppearance(attrs, v.Theme().Dark)
	if err != nil {
		return err
	}
	attrs = expanded
	if len(attrs) > 0 {
		node := &xmlNode{
			tag: v.GetTag(), attrs: attrs,
			source: "ViewConfig", line: 1, column: 1,
		}
		if err := inf.applyAttrs(v, kindForView(v), node); err != nil {
			return err
		}
	}
	if err := v.applyConfiguredStates(attrs); err != nil {
		return err
	}
	applyLayoutConfig(v, config.Layout)
	if err := v.applyEventConfig(config.Events); err != nil {
		return err
	}
	v.baseConfig = cloneViewConfig(config)
	return nil
}

func cloneViewConfig(config ViewConfig) ViewConfig {
	config.Attributes = cloneAttributes(config.Attributes)
	if config.Layout.Flex != nil {
		flex := *config.Layout.Flex
		config.Layout.Flex = &flex
	}
	if config.Layout.Grid != nil {
		grid := *config.Layout.Grid
		config.Layout.Grid = &grid
	}
	return config
}

func cloneAttributes(attrs Attributes) Attributes {
	if attrs == nil {
		return nil
	}
	clone := make(Attributes, len(attrs))
	for name, value := range attrs {
		clone[name] = value
	}
	return clone
}

func (v *View) reapplyThemeConfig() {
	if v == nil || !v.configApplied {
		return
	}
	config := cloneViewConfig(v.baseConfig)
	config.Events = EventConfig{}
	_ = v.ApplyConfig(config)
}

func applyLayoutConfig(v *View, config LayoutConfig) {
	if v == nil {
		return
	}
	if config.HasWidth || config.Width != 0 {
		v.lp.Width = config.Width
		v.lp.WidthLength = Length{}
	}
	if config.HasHeight || config.Height != 0 {
		v.lp.Height = config.Height
		v.lp.HeightLength = Length{}
	}
	if config.HasWidthLength || config.WidthLength.isSet() {
		v.lp.Width = WrapContent
		v.lp.WidthLength = config.WidthLength
	}
	if config.HasHeightLength || config.HeightLength.isSet() {
		v.lp.Height = WrapContent
		v.lp.HeightLength = config.HeightLength
	}
	if config.HasMinWidth || config.MinWidth > 0 {
		v.SetMinimumWidth(config.MinWidth)
	}
	if config.HasMinHeight || config.MinHeight > 0 {
		v.SetMinimumHeight(config.MinHeight)
	}
	if config.HasMinWidthLength || config.MinWidthLength.isSet() {
		v.SetMinimumWidthLength(config.MinWidthLength)
	}
	if config.HasMinHeightLength || config.MinHeightLength.isSet() {
		v.SetMinimumHeightLength(config.MinHeightLength)
	}
	if config.HasMaxWidth || config.MaxWidth > 0 {
		v.SetMaximumWidth(config.MaxWidth)
	}
	if config.HasMaxHeight || config.MaxHeight > 0 {
		v.SetMaximumHeight(config.MaxHeight)
	}
	if config.HasMaxWidthLength || config.MaxWidthLength.isSet() {
		v.SetMaximumWidthLength(config.MaxWidthLength)
	}
	if config.HasMaxHeightLength || config.MaxHeightLength.isSet() {
		v.SetMaximumHeightLength(config.MaxHeightLength)
	}
	if config.HasAspectRatio || config.AspectRatio != 0 {
		v.SetAspectRatio(config.AspectRatio)
	}
	if config.Weight > 0 {
		v.lp.Weight = config.Weight
	}
	if config.Gravity != 0 {
		v.lp.Gravity = config.Gravity
	}
	if config.Margins != (Insets{}) {
		v.lp.Margins = config.Margins
	}
	if config.Position != PositionFlow {
		v.lp.Position = config.Position
	}
	if config.PositionOffsets != (PositionOffsets{}) {
		v.lp.PositionOffsets = config.PositionOffsets
	}
	if config.LayerOrder != 0 {
		v.lp.LayerOrder = config.LayerOrder
		if v.parent != nil {
			v.parent.View.layerChildren = nil
			v.parent.View.RequestComposition()
		}
	}
	if config.ArrangementOrder != 0 {
		v.lp.ArrangementOrder = config.ArrangementOrder
		if v.parent != nil {
			v.parent.View.arrangedChildren = nil
		}
	}
	if config.PositionArea {
		v.lp.PositionArea = true
	}
	if config.OverflowX != OverflowHidden || config.OverflowY != OverflowHidden {
		v.SetOverflowAxes(config.OverflowX, config.OverflowY)
	}
	if config.Flex != nil {
		flex := *config.Flex
		v.lp.Flex = &flex
	}
	if config.Grid != nil {
		grid := *config.Grid
		v.lp.Grid = &grid
	}
	v.RequestLayout()
}

func kindForView(v *View) viewKind {
	if v == nil {
		return kindView
	}
	switch v.GetTag() {
	case "LinearLayout":
		return kindLinear
	case "FlexLayout":
		return kindFlex
	case "GridLayout":
		return kindGrid
	case "RadioGroup":
		return kindRadioGroup
	case "FrameLayout":
		return kindFrame
	case "ScrollView":
		return kindScroll
	case "TextView", "Button", "PrimaryButton":
		return kindText
	case "EditText":
		return kindEdit
	case "CheckBox", "RadioButton":
		return kindChoice
	case "Spinner":
		return kindSpinner
	case "ImageView":
		return kindImage
	case "TabView":
		return kindTab
	case "ComboBox":
		return kindCombo
	case "Autocomplete":
		return kindAutocomplete
	case "RichTextEditor":
		return kindRichText
	case "Markdown":
		return kindMarkdown
	case "CodeEditor":
		return kindCode
	case "DiffViewer":
		return kindDiff
	case "SurfaceView":
		return kindSurface
	case "View":
		return kindView
	default:
		return kindCustom
	}
}

func (v *View) applyEventConfig(config EventConfig) error {
	if v == nil {
		return nil
	}
	bindings := []struct {
		action    EventAction
		types     []EventType
		clickable bool
	}{
		{config.Click, []EventType{EventClick}, true},
		{config.LongClick, []EventType{EventLongPress}, true},
		{config.DoubleClick, []EventType{EventDblClick}, true},
		{config.ContextMenu, []EventType{EventContextMenu}, true},
		{config.ValueChanged, []EventType{EventChange}, false},
		{config.Submit, []EventType{EventSubmit}, false},
		{config.FocusChanged, []EventType{EventFocus, EventBlur}, false},
	}
	for _, binding := range bindings {
		if binding.action.ID == "" && binding.action.Handler == nil {
			continue
		}
		handler, err := v.resolveEventAction(binding.action)
		if err != nil {
			return err
		}
		for _, typ := range binding.types {
			if v.propListeners != nil && v.propListeners[typ] != nil {
				return fmt.Errorf("view: primary handler for %q is already configured", typ)
			}
		}
		if binding.clickable {
			v.clickable = true
		}
		for _, typ := range binding.types {
			v.setPropertyListener(typ, handler)
		}
	}
	return nil
}

func (v *View) resolveEventAction(action EventAction) (EventListener, error) {
	if action.ID != "" && action.Handler != nil {
		return nil, errors.New("view: event action cannot set both ID and Handler")
	}
	if action.Handler != nil {
		return action.Handler, nil
	}
	if action.ID == "" {
		return nil, nil
	}
	provider, ok := v.Context().(ViewActionProvider)
	if !ok {
		return nil, errors.New("view: event action registry is unavailable")
	}
	resolved, ok := provider.ResolveViewAction(action.ID)
	if !ok {
		return nil, fmt.Errorf("view: event action %q is not registered", action.ID)
	}
	ctx := v.Context()
	return func(event *Event) {
		resolved(ctx, event)
	}, nil
}
