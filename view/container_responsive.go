package view

import (
	"fmt"
	"strings"
)

// ContainerResponsiveRule changes common View attributes when the nearest
// explicit constraint area matches its width and/or height range.
type ContainerResponsiveRule struct {
	MinWidth   float32
	MaxWidth   float32
	MinHeight  float32
	MaxHeight  float32
	Style      string
	Attributes Attributes
}

// ContainerResponsiveRuleSet is immutable after installation. Rules are
// evaluated in declaration order and Default restores the base configuration.
type ContainerResponsiveRuleSet struct {
	Default ContainerResponsiveRule
	Rules   []ContainerResponsiveRule
}

// SetConstraintArea declares that descendants use this View's measured content
// box as their nearest container-rule constraint. The area never derives rule
// matches from its own final content size.
func (v *View) SetConstraintArea(enabled bool) *View {
	if v == nil {
		return nil
	}
	if v.constraintArea != enabled {
		v.constraintArea = enabled
		v.constraintSizeValid = false
		v.measured = false
		if v.root != nil {
			v.root.markFullDirty()
		}
		v.RequestLayout()
	}
	return v
}

// IsConstraintArea reports whether this View establishes container-rule
// constraints for its descendants.
func (v *View) IsConstraintArea() bool {
	return v != nil && v.constraintArea
}

// SetContainerResponsiveRules installs a declarative rule set. A nil set
// restores the View's captured base configuration.
func (v *View) SetContainerResponsiveRules(rules *ContainerResponsiveRuleSet) *View {
	if v == nil {
		return nil
	}
	if v.containerRuleSnapshot != nil {
		v.restoreContainerRuleSnapshot()
	}
	v.containerRules = rules
	v.containerRuleSnapshot = nil
	v.containerRuleSelection = nil
	v.containerRuleError = nil
	if rules == nil {
		v.RequestLayout()
		return v
	}
	if v.root != nil {
		v.root.markFullDirty()
	}
	if area := nearestConstraintArea(v.parentView()); area != nil {
		area.measured = false
	}
	v.RequestLayout()
	return v
}

// ContainerResponsiveRules returns the installed immutable rule set.
func (v *View) ContainerResponsiveRules() *ContainerResponsiveRuleSet {
	if v == nil {
		return nil
	}
	return v.containerRules
}

// LastContainerRuleError reports the most recent configuration error while
// applying or restoring a container-matched rule.
func (v *View) LastContainerRuleError() error {
	if v == nil {
		return nil
	}
	return v.containerRuleError
}

func (r *ContainerResponsiveRuleSet) match(width, height float32) *ContainerResponsiveRule {
	if r == nil {
		return nil
	}
	for index := range r.Rules {
		rule := &r.Rules[index]
		if rule.MinWidth > 0 && width < rule.MinWidth {
			continue
		}
		if rule.MaxWidth > 0 && width > rule.MaxWidth {
			continue
		}
		if rule.MinHeight > 0 && height < rule.MinHeight {
			continue
		}
		if rule.MaxHeight > 0 && height > rule.MaxHeight {
			continue
		}
		return rule
	}
	return &r.Default
}

func (v *View) applyContainerResponsiveRules() {
	if v == nil || v.containerRules == nil {
		return
	}
	area := nearestConstraintArea(v.parentView())
	if area == nil {
		if v.containerRuleSelection != nil && v.containerRuleSnapshot != nil {
			v.responsiveApplying = true
			v.restoreContainerRuleSnapshot()
			v.responsiveApplying = false
			v.containerRuleSelection = nil
			v.measured = false
		}
		return
	}
	if !area.constraintSizeValid {
		return
	}
	rule := v.containerRules.match(
		area.constraintSize.Width,
		area.constraintSize.Height,
	)
	if rule == nil || v.containerRuleSelection == rule {
		return
	}
	if v.containerRuleSnapshot == nil {
		v.containerRuleSnapshot = v.captureContainerRuleSnapshot()
	}
	v.responsiveApplying = true
	defer func() {
		v.responsiveApplying = false
	}()
	v.restoreContainerRuleSnapshot()
	v.containerRuleSelection = rule
	if err := applyContainerResponsiveRule(v, rule); err != nil {
		v.restoreContainerRuleSnapshot()
		v.containerRuleError = err
		v.measured = false
		v.stateVersion.Add(1)
		return
	}
	v.containerRuleError = nil
	v.containerRuleApplied++
	v.measured = false
	v.layoutDirty = true
	v.layoutSubtreeDirty = true
	v.stateVersion.Add(1)
}

func nearestConstraintArea(view *View) *View {
	for current := view; current != nil; current = current.parentView() {
		if current.constraintArea {
			return current
		}
	}
	return nil
}

// applyContainerRulesInSubtree evaluates descendants before a parent layout
// manager computes their MeasureSpecs, so layout attributes selected by a rule
// participate in the same layout frame. Nested constraint areas stop the walk
// and apply their own descendants once their own constraint is known.
func (v *View) applyContainerRulesInSubtree() {
	if v == nil {
		return
	}
	for _, child := range v.children {
		if child == nil {
			continue
		}
		child.applyContainerResponsiveRules()
		if child.constraintArea {
			continue
		}
		child.applyContainerRulesInSubtree()
	}
}

func applyContainerResponsiveRule(
	view *View,
	rule *ContainerResponsiveRule,
) error {
	if view == nil || rule == nil {
		return nil
	}
	attrs := make([]xmlAttr, 0, len(rule.Attributes)+8)
	if rule.Style != "" && view.Resources() != nil {
		styleAttrs, err := view.Resources().styleAttributesMode(
			view.Theme().Dark,
			rule.Style,
		)
		if err != nil {
			return err
		}
		attrs = append(attrs, styleAttrs...)
	}
	names := make([]string, 0, len(rule.Attributes))
	for name := range rule.Attributes {
		names = append(names, name)
	}
	// Attribute maps are declarative sets. Sorting makes duplicate overrides
	// deterministic when a rule explicitly replaces a style item.
	sortStrings(names)
	for _, name := range names {
		attrs = append(attrs, xmlAttr{name: name, value: rule.Attributes[name]})
	}
	inf := &inflater{
		res: view.Resources(),
		ctx: view.Context(),
		ids: make(map[int]string),
	}
	expanded, err := inf.expandTextAppearance(attrs, view.Theme().Dark)
	if err != nil {
		return err
	}
	for _, attr := range expanded {
		if !isContainerRuleAttribute(attr.name) {
			return fmt.Errorf(
				"view: container rule attribute %q is not supported",
				attr.name,
			)
		}
	}
	if len(expanded) == 0 {
		return nil
	}
	node := &xmlNode{
		tag: view.GetTag(), attrs: expanded,
		source: "ContainerResponsiveRule", line: 1, column: 1,
	}
	if err := inf.applyAttrs(view, kindForView(view), node); err != nil {
		return err
	}
	return nil
}

func isContainerRuleAttribute(name string) bool {
	if strings.HasPrefix(name, "layout_") {
		return true
	}
	switch name {
	case "visibility", "enabled", "clickable", "focusable",
		"padding", "paddingLeft", "paddingTop", "paddingRight", "paddingBottom",
		"minWidth", "minHeight", "maxWidth", "maxHeight", "aspectRatio",
		"background", "borderWidth", "borderColor",
		"radius",
		"filter", "backdropFilter",
		"alpha", "translationX", "translationY",
		"scaleX", "scaleY", "rotation", "transformOrigin", "elevation",
		"blendMode", "skewX", "skewY", "rotateX", "rotateY", "perspective",
		"maskPath", "maskLuminance", "maskInvert", "maskOpacity", "shader",
		"textColor", "textSize", "bold", "fontWeight", "fontFamily",
		"italic", "underline", "strikeThrough",
		"lineHeight", "lineHeightMultiplier", "letterSpacing":
		return true
	default:
		return false
	}
}

// sortStrings is kept local so container-rule evaluation does not allocate a
// dependency on attribute declaration order.
func sortStrings(values []string) {
	for index := 1; index < len(values); index++ {
		for current := index; current > 0 &&
			values[current] < values[current-1]; current-- {
			values[current], values[current-1] = values[current-1], values[current]
		}
	}
}
