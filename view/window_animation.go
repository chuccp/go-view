package view

import (
	"fmt"
	"strings"
	"time"
)

// WindowAnimation is a visual-only window or dialog transition.
type WindowAnimation struct {
	tracks []animatorSpec
}

// WindowAnimation loads an @anim resource for a Window enter or exit.
func (r *Resources) WindowAnimation(name string) (*WindowAnimation, error) {
	if r == nil {
		return nil, fmt.Errorf("view: resources are unavailable")
	}
	name = strings.TrimSpace(name)
	if typ, resource, ok := parseRef(name); ok {
		if typ != "anim" {
			return nil, fmt.Errorf("view: %q is not an @anim resource", name)
		}
		name = resource
	}
	return r.loadWindowAnimationFor(baseContext{}, name)
}

func (a *WindowAnimation) start(v *View, reverse bool, onEnd func()) *propertyAnimationState {
	if a == nil || v == nil {
		if onEnd != nil {
			onEnd()
		}
		return nil
	}
	tracks := make([]*propertyTrack, 0, len(a.tracks))
	for _, spec := range a.tracks {
		from, to := spec.from, spec.to
		if reverse {
			from, to = to, from
		}
		if !spec.hasFrom {
			from = propertyValue(v, spec.property)
		}
		tracks = append(tracks, &propertyTrack{
			target: v, property: spec.property,
			from: from, to: to, duration: spec.duration,
			startDelay: spec.startDelay, repeatCount: spec.repeatCount,
			interpolator: spec.interpolator,
		})
	}
	for _, track := range tracks {
		setPropertyValue(track.target, track.property, track.from)
	}
	return startPropertyAnimation(tracks, onEnd, nil)
}

func defaultDialogWindowAnimation(enter bool) *WindowAnimation {
	motion := defaultMotionScale()
	alphaFrom, alphaTo := float32(0), float32(1)
	offsetFrom, offsetTo := float32(8), float32(0)
	scaleFrom, scaleTo := float32(0.98), float32(1)
	if !enter {
		alphaFrom, alphaTo = 1, 0
		offsetFrom, offsetTo = 0, 4
		scaleFrom, scaleTo = 1, 0.98
	}
	return &WindowAnimation{tracks: []animatorSpec{
		{property: PropertyAlpha, from: alphaFrom, to: alphaTo, hasFrom: true, duration: motion.Medium, interpolator: FastOutSlowIn},
		{property: PropertyTranslationY, from: offsetFrom, to: offsetTo, hasFrom: true, duration: motion.Medium, interpolator: FastOutSlowIn},
		{property: PropertyScaleX, from: scaleFrom, to: scaleTo, hasFrom: true, duration: motion.Medium, interpolator: FastOutSlowIn},
		{property: PropertyScaleY, from: scaleFrom, to: scaleTo, hasFrom: true, duration: motion.Medium, interpolator: FastOutSlowIn},
	}}
}

func (r *Resources) dialogWindowAnimation(ctx Context, enter bool) *WindowAnimation {
	if r == nil || ctx == nil {
		return defaultDialogWindowAnimation(enter)
	}
	provider, ok := ctx.(ThemeStyleProvider)
	if !ok || provider.ThemeStyleName() == "" {
		return defaultDialogWindowAnimation(enter)
	}
	themeAttrs, err := r.styleAttributesMode(themeOf(ctx).Dark, provider.ThemeStyleName())
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	styleRef := styleItemValue(themeAttrs, "dialogAnimationStyle")
	if styleRef == "" {
		return defaultDialogWindowAnimation(enter)
	}
	dialogAttrs, err := r.styleAttributesMode(themeOf(ctx).Dark, styleRef)
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	attrName := "dialogExitAnimation"
	if enter {
		attrName = "dialogEnterAnimation"
	}
	resourceRef := styleItemValue(dialogAttrs, attrName)
	if resourceRef == "" {
		return defaultDialogWindowAnimation(enter)
	}
	typ, name, ok := parseRef(resourceRef)
	if !ok || typ != "anim" {
		return defaultDialogWindowAnimation(enter)
	}
	animation, err := r.loadWindowAnimationFor(ctx, name)
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	return animation
}

func (r *Resources) windowAnimation(ctx Context, enter bool) *WindowAnimation {
	if r == nil || ctx == nil {
		return defaultDialogWindowAnimation(enter)
	}
	provider, ok := ctx.(ThemeStyleProvider)
	if !ok || provider.ThemeStyleName() == "" {
		return defaultDialogWindowAnimation(enter)
	}
	themeAttrs, err := r.styleAttributesMode(themeOf(ctx).Dark, provider.ThemeStyleName())
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	styleRef := styleItemValue(themeAttrs, "windowAnimationStyle")
	if styleRef == "" {
		return defaultDialogWindowAnimation(enter)
	}
	windowAttrs, err := r.styleAttributesMode(themeOf(ctx).Dark, styleRef)
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	attrName := "windowExitAnimation"
	if enter {
		attrName = "windowEnterAnimation"
	}
	ref := styleItemValue(windowAttrs, attrName)
	if ref == "" {
		return defaultDialogWindowAnimation(enter)
	}
	animation, err := r.WindowAnimation(ref)
	if err != nil {
		return defaultDialogWindowAnimation(enter)
	}
	return animation
}

func styleItemValue(attrs []xmlAttr, name string) string {
	value := ""
	for _, attr := range attrs {
		if attr.name == name {
			value = strings.TrimSpace(attr.value)
		}
	}
	return value
}

func (r *Resources) loadWindowAnimationFor(ctx Context, name string) (*WindowAnimation, error) {
	root := r.animators["anim/"+name]
	if root == nil {
		return nil, fmt.Errorf("view: window animation %q not found", name)
	}
	animation := &WindowAnimation{}
	var appendNode func(*xmlNode) error
	appendNode = func(node *xmlNode) error {
		if node.tag == "set" {
			for _, child := range node.children {
				if err := appendNode(child); err != nil {
					return err
				}
			}
			return nil
		}
		duration := defaultMotionScale().Medium
		if value, ok := node.attr("duration"); ok {
			resolved, err := r.animatorDurationFor(ctx, value)
			if err != nil {
				return err
			}
			duration = resolved
		}
		interpolator := FastOutSlowIn
		if value, ok := node.attr("interpolator"); ok {
			resolved, err := AnimatorInterpolator(value)
			if err != nil {
				return err
			}
			interpolator = resolved
		}
		switch node.tag {
		case "alpha":
			from, to := float32(1), float32(1)
			var err error
			if value, ok := node.attr("fromAlpha"); ok {
				from, err = parseFloat(value)
				if err != nil {
					return err
				}
			}
			if value, ok := node.attr("toAlpha"); ok {
				to, err = parseFloat(value)
				if err != nil {
					return err
				}
			}
			animation.tracks = append(animation.tracks, animatorSpec{
				property: PropertyAlpha, from: from, to: to, hasFrom: true,
				duration: duration, interpolator: interpolator,
			})
		case "translate":
			if value, ok := node.attr("fromXDelta"); ok {
				from, err := parseAnimatorValue(value)
				if err != nil {
					return err
				}
				to, _ := parseAnimatorValue(attrValue(node, "toXDelta", "0dp"))
				animation.tracks = append(animation.tracks, animatorSpec{
					property: PropertyTranslationX, from: from, to: to, hasFrom: true,
					duration: duration, interpolator: interpolator,
				})
			}
			if value, ok := node.attr("fromYDelta"); ok {
				from, err := parseAnimatorValue(value)
				if err != nil {
					return err
				}
				to, _ := parseAnimatorValue(attrValue(node, "toYDelta", "0dp"))
				animation.tracks = append(animation.tracks, animatorSpec{
					property: PropertyTranslationY, from: from, to: to, hasFrom: true,
					duration: duration, interpolator: interpolator,
				})
			}
		case "scale":
			scaleX := scaleSpec(node, PropertyScaleX, "fromXScale", "toXScale", duration, interpolator)
			scaleY := scaleSpec(node, PropertyScaleY, "fromYScale", "toYScale", duration, interpolator)
			animation.tracks = append(animation.tracks, scaleX, scaleY)
		default:
			return fmt.Errorf("view: unsupported window animation node <%s>", node.tag)
		}
		return nil
	}
	if err := appendNode(root); err != nil {
		return nil, err
	}
	if len(animation.tracks) == 0 {
		return nil, fmt.Errorf("view: window animation %q has no tracks", name)
	}
	return animation, nil
}

func attrValue(node *xmlNode, name, fallback string) string {
	if node == nil {
		return fallback
	}
	if value, ok := node.attr(name); ok {
		return value
	}
	return fallback
}

func scaleSpec(
	node *xmlNode,
	property Property,
	fromName, toName string,
	duration time.Duration,
	interpolator Interpolator,
) animatorSpec {
	from, _ := parseFloat(attrValue(node, fromName, "1"))
	to, _ := parseFloat(attrValue(node, toName, "1"))
	return animatorSpec{
		property: property, from: from, to: to, hasFrom: true,
		duration: duration, interpolator: interpolator,
	}
}
