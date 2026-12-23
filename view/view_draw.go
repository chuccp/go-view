package view

func (v *View) drawSelf(c Canvas) {
	alpha := v.effectiveAlpha()
	var fill, stroke Color
	var borderWidth, radius, elevation float32
	if style, ok := v.cachedDrawStyle(); ok {
		fill = style.fill.Alpha(alpha)
		borderWidth = style.borderWidth
		stroke = style.border.Alpha(alpha)
		radius = style.radius
		elevation = style.elevation
	} else {
		// Preserve the original hot path for ordinary retained views. Material
		// style resolution, state layers, ripple and elevation are opt-in.
		fill = v.backgroundForState().Alpha(alpha)
		borderWidth = v.borderWidth
		stroke = v.borderColor.Alpha(alpha)
		radius = v.radius
		elevation = v.resolvedElevation()
	}
	r := Rect{Right: v.measuredW, Bottom: v.measuredH}

	v.drawBackdropFilters(c, r)
	v.drawShadows(c, r, radius, alpha)
	if v.visual != nil || v.transformSnapshot().Elevation > 0 {
		v.drawElevation(c, r, radius, elevation, alpha)
	}
	customBackground := v.drawBackgroundLayers(c, r, radius, alpha)
	if !customBackground && fill.A != 0 {
		p := Paint{Color: fill}
		DrawRoundRectRadii(c, r, v.resolvedCornerRadii(), p)
	}
	if v.visual != nil && v.visual.styleValid && v.visual.set != nil {
		if opacity := v.CurrentStateLayerOpacity(); opacity > 0 {
			p := Paint{Color: v.visual.set.Layer.Alpha(opacity * alpha)}
			DrawRoundRectRadii(c, r, v.resolvedCornerRadii(), p)
		}
	}
	if v.visual != nil {
		v.drawRipple(c, r, radius, alpha)
	}
	v.drawInsetShadows(c, r, radius, alpha)
	if border := v.resolvedBoxBorder(); border != nil {
		v.drawBoxBorder(c, r, alpha)
	} else if borderWidth > 0 && stroke.A != 0 {
		p := Paint{Color: stroke, StrokeWidth: borderWidth}
		strokeRect := r.Inflate(-borderWidth / 2)
		strokeRadius := max(radius-borderWidth/2, 0)
		if v.borderDashed {
			drawDashedRoundRect(c, strokeRect, strokeRadius, v.borderDash, v.borderGap, p)
		} else if strokeRadius > 0 {
			c.DrawRoundRect(strokeRect, strokeRadius, p)
		} else {
			c.DrawRect(strokeRect, p)
		}
	}

	if d, ok := v.content.(Drawer); ok {
		c.Save()
		c.Translate(v.padding.Left, v.padding.Top)
		c.ClipRect(v.contentRect())
		d.DrawContent(v, c, v.contentRect())
		c.Restore()
	}
}

func (v *View) visualBounds() Rect {
	if v == nil {
		return Rect{}
	}
	bounds := v.absoluteBounds()
	overflow := max(float32(2), shadowOverflow(v.resolvedShadows()))
	overflow = max(overflow, outsideBorderOverflow(v.resolvedBoxBorder()))
	if elevation := v.resolvedElevation(); elevation > 0 {
		overflow += elevation * 2
	}
	bounds.Left -= overflow + v.visualOverflow.Left
	bounds.Top -= overflow + v.visualOverflow.Top
	bounds.Right += overflow + v.visualOverflow.Right
	bounds.Bottom += overflow + v.visualOverflow.Bottom
	return bounds
}

func (v *View) visualBoundsLocal() Rect {
	if v == nil {
		return Rect{}
	}
	overflow := max(float32(2), shadowOverflow(v.resolvedShadows()))
	overflow = max(overflow, outsideBorderOverflow(v.resolvedBoxBorder()))
	if elevation := v.resolvedElevation(); elevation > 0 {
		overflow += elevation * 2
	}
	return Rect{
		Left:   -overflow - v.visualOverflow.Left,
		Top:    -overflow - v.visualOverflow.Top,
		Right:  v.measuredW + overflow + v.visualOverflow.Right,
		Bottom: v.measuredH + overflow + v.visualOverflow.Bottom,
	}
}

func rectsIntersect(a, b Rect) bool {
	return a.Left < b.Right && a.Right > b.Left &&
		a.Top < b.Bottom && a.Bottom > b.Top
}

func (v *View) drawElevation(c Canvas, bounds Rect, radius, elevation, alpha float32) {
	if elevation <= 0 || c == nil {
		return
	}
	levels := min(int(elevation*2+0.5), 6)
	if levels < 1 {
		levels = 1
	}
	for i := levels; i >= 1; i-- {
		spread := float32(i) * 0.9
		ring := bounds.Inflate(spread)
		ringRadius := radius + spread
		opacity := 0.025 * elevation / float32(i) * alpha
		c.DrawRoundRect(ring, ringRadius, Paint{
			Color:       RGB(0, 0, 0).Alpha(opacity),
			StrokeWidth: 1,
		})
	}
}

func (v *View) drawRipple(c Canvas, bounds Rect, radius, alpha float32) {
	if v == nil || c == nil || v.visual == nil || v.visual.set == nil {
		return
	}
	originX, originY, rippleRadius, opacity, ok := v.currentRipple()
	if !ok || rippleRadius <= 0 || opacity <= 0 {
		return
	}
	color := v.visual.set.Layer.Alpha(opacity * alpha)
	for y := float32(int(bounds.Top)); y < bounds.Bottom; y++ {
		left, right := roundedRectRow(bounds, radius, y)
		dy := y + 0.5 - (bounds.Top + originY)
		if dy < -rippleRadius || dy > rippleRadius {
			continue
		}
		half := sqrtf(rippleRadius*rippleRadius - dy*dy)
		left = max(left, bounds.Left+originX-half)
		right = min(right, bounds.Left+originX+half)
		if right > left {
			c.DrawRect(Rect{
				Left: left, Top: y,
				Right: right, Bottom: y + 1,
			}, Paint{Color: color})
		}
	}
}

func roundedRectRow(r Rect, radius, y float32) (float32, float32) {
	left, right := r.Left, r.Right
	py := y + 0.5
	if radius <= 0 {
		return left, right
	}
	var dy float32
	if py < r.Top+radius {
		dy = r.Top + radius - py
	} else if py > r.Bottom-radius {
		dy = py - (r.Bottom - radius)
	} else {
		return left, right
	}
	if dy >= radius {
		return 0, 0
	}
	inset := radius - sqrtf(radius*radius-dy*dy)
	return left + inset, right - inset
}

func (v *View) backgroundForState() Color {
	if v.hasFaces {
		if !v.isDisabled() {
			if v.pressed {
				return v.faces[2]
			}
			if v.hovered {
				return v.faces[1]
			}
		}
		return v.faces[0]
	}
	return v.bg
}
