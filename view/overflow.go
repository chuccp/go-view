package view

// SetOverflow controls descendant clipping on both axes.
func (v *View) SetOverflow(mode OverflowMode) *View {
	return v.SetOverflowAxes(mode, mode)
}

// SetOverflowAxes controls descendant clipping independently on each axis.
func (v *View) SetOverflowAxes(horizontal, vertical OverflowMode) *View {
	if v == nil {
		return nil
	}
	if v.overflowX == horizontal && v.overflowY == vertical {
		return v
	}
	v.overflowX, v.overflowY = horizontal, vertical
	v.RequestComposition()
	return v
}

// SetClipPath sets an optional path that clips descendant drawing and hit
// testing. Coordinates are in this View's content area. A nil path clears it.
func (v *View) SetClipPath(path *Path) *View {
	if v == nil {
		return nil
	}
	if path == nil || path.IsEmpty() {
		v.clipPath = nil
	} else {
		v.clipPath = path.Clone()
	}
	v.RequestComposition()
	return v
}

// SetClipRadius clips descendants to the View's content area with uniform
// rounded corners. A non-positive radius clears the rounded clip while keeping
// the rectangular overflow behavior.
func (v *View) SetClipRadius(radius float32) *View {
	if v == nil {
		return nil
	}
	if radius <= 0 {
		return v.SetClipRadii(CornerRadii{})
	}
	return v.SetClipRadii(UniformCornerRadii(radius))
}

// SetClipRadii clips descendants to the View's content area using independent
// elliptical corner radii. All-zero radii clear the rounded clip. Coordinates
// are resolved against the current content area, matching the border surface.
func (v *View) SetClipRadii(radii CornerRadii) *View {
	if v == nil {
		return nil
	}
	rounded := maxRadius(radii) > 0
	if v.clipRounded == rounded && (!rounded || v.clipRadii == radii) {
		return v
	}
	v.clipRounded = rounded
	if rounded {
		v.clipRadii = radii
	} else {
		v.clipRadii = CornerRadii{}
	}
	v.RequestComposition()
	return v
}

// ClipRadius returns the effective uniform rounded clip radius, or zero when
// descendant clipping is rectangular.
func (v *View) ClipRadius() float32 {
	if v == nil || !v.clipRounded {
		return 0
	}
	return min(
		min(v.clipRadii.TopLeftX, v.clipRadii.TopRightX),
		min(v.clipRadii.BottomRightX, v.clipRadii.BottomLeftX),
		min(min(v.clipRadii.TopLeftY, v.clipRadii.TopRightY),
			min(v.clipRadii.BottomRightY, v.clipRadii.BottomLeftY)),
	)
}

// ClipRadii returns the retained independent corner clip radii normalized to
// the current content area.
func (v *View) ClipRadii() CornerRadii {
	if v == nil || !v.clipRounded {
		return CornerRadii{}
	}
	return NormalizeCornerRadii(v.contentRect(), v.clipRadii)
}
