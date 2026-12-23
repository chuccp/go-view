package view

import (
	"fmt"
	"strings"
	"time"
)

// LayoutTransition describes visual-only transitions for appearing and changed
// layout bounds. It never participates in measure or layout.
type LayoutTransition struct {
	AppearDuration    time.Duration
	ChangeDuration    time.Duration
	DisappearDuration time.Duration
	AppearOffsetY     float32
	Interpolator      Interpolator
}

// DefaultLayoutTransition returns the standard fade/slide transition.
func DefaultLayoutTransition() *LayoutTransition {
	motion := defaultMotionScale()
	return &LayoutTransition{
		AppearDuration:    motion.Medium,
		ChangeDuration:    motion.Medium,
		DisappearDuration: motion.Medium,
		AppearOffsetY:     8,
		Interpolator:      FastOutSlowIn,
	}
}

// SetLayoutTransition installs a visual layout transition.
func (v *View) SetLayoutTransition(transition *LayoutTransition) *View {
	if v != nil {
		v.layoutTransition = transition
	}
	return v
}

// SetAnimateLayoutChanges enables layout transitions for direct descendants.
func (v *View) SetAnimateLayoutChanges(enabled bool) *View {
	if v != nil {
		v.animateLayoutChanges = enabled
	}
	return v
}

func (r *Resources) LoadLayoutTransition(name string) (*LayoutTransition, error) {
	return r.LoadLayoutTransitionFor(baseContext{}, name)
}

func (r *Resources) LoadLayoutTransitionFor(ctx Context, name string) (*LayoutTransition, error) {
	if r == nil {
		return nil, fmt.Errorf("view: resources are unavailable")
	}
	if ctx == nil {
		ctx = baseContext{}
	}
	name = strings.TrimPrefix(strings.TrimSpace(name), "@animator/")
	root := r.animators["animator/"+name]
	if root == nil {
		return nil, fmt.Errorf("view: animator resource %q not found", name)
	}
	transition := DefaultLayoutTransition()
	if root.tag != "layoutTransition" && root.tag != "set" && root.tag != "selector" {
		return nil, fmt.Errorf("view: layout transition %q must use <layoutTransition>", name)
	}
	var apply func(node *xmlNode) error
	apply = func(node *xmlNode) error {
		for _, attr := range node.attrs {
			value := strings.TrimSpace(attr.value)
			switch attr.name {
			case "appearDuration", "changeDuration", "disappearDuration":
				duration, err := r.animatorDurationFor(ctx, value)
				if err != nil {
					return err
				}
				switch attr.name {
				case "appearDuration":
					transition.AppearDuration = duration
				case "changeDuration":
					transition.ChangeDuration = duration
				case "disappearDuration":
					transition.DisappearDuration = duration
				}
			case "appearOffsetY":
				offset, err := parseAnimatorValue(value)
				if err != nil {
					return err
				}
				transition.AppearOffsetY = offset
			case "interpolator":
				interpolator, err := AnimatorInterpolator(value)
				if err != nil {
					return err
				}
				transition.Interpolator = interpolator
			}
		}
		for _, child := range node.children {
			if err := apply(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := apply(root); err != nil {
		return nil, err
	}
	return transition, nil
}

func (v *View) effectiveLayoutTransition() *LayoutTransition {
	for current := v; current != nil; current = current.parentView() {
		if current.layoutTransition != nil {
			return current.layoutTransition
		}
		if current.animateLayoutChanges {
			return DefaultLayoutTransition()
		}
	}
	return nil
}
