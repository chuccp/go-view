package view

import (
	"math"
	"sort"
)

// BackgroundLayer paints one retained background layer.
type BackgroundLayer interface {
	drawBackground(c Canvas, bounds Rect, radius, alpha float32)
}

type radiiBackgroundLayer interface {
	drawBackgroundWithRadii(c Canvas, bounds Rect, radii CornerRadii, alpha float32)
}

// ColorBackground fills the whole rounded View.
type ColorBackground struct {
	Color Color
}

func (b ColorBackground) drawBackground(c Canvas, bounds Rect, radius, alpha float32) {
	b.drawBackgroundWithRadii(c, bounds, UniformCornerRadii(radius), alpha)
}

func (b ColorBackground) drawBackgroundWithRadii(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
) {
	color := b.Color.Alpha(alpha)
	if color.A == 0 {
		return
	}
	paint := Paint{Color: color}
	DrawRoundRectRadii(c, bounds, radii, paint)
}

// LinearGradientBackground fills the View with a retained linear gradient.
type LinearGradientBackground struct {
	Gradient *LinearGradient
	Relative bool
}

// RadialGradientBackground paints a radial gradient in DIPs relative to the
// View bounds. A non-positive Radius uses half the larger View dimension.
type RadialGradientBackground struct {
	Center   Point
	Radius   float32
	Stops    []GradientStop
	Alpha    float32
	Relative bool
}

func (b RadialGradientBackground) drawBackground(c Canvas, bounds Rect, radius, alpha float32) {
	b.drawBackgroundWithRadii(c, bounds, UniformCornerRadii(radius), alpha)
}

func (b RadialGradientBackground) drawBackgroundWithRadii(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
) {
	if c == nil || len(b.Stops) == 0 || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	width := max(int(math.Ceil(float64(bounds.Width()))), 1)
	height := max(int(math.Ceil(float64(bounds.Height()))), 1)
	centerX, centerY := b.Center.X, b.Center.Y
	spread := b.Radius
	if b.Relative {
		centerX *= bounds.Width()
		centerY *= bounds.Height()
		spread *= max(bounds.Width(), bounds.Height())
	}
	if spread <= 0 {
		spread = max(bounds.Width(), bounds.Height()) / 2
	}
	stops := sortedGradientStops(b.Stops)
	pixels := make([]byte, width*height*4)
	for y := 0; y < height; y++ {
		dy := float32(y) + 0.5 - centerY
		for x := 0; x < width; x++ {
			dx := float32(x) + 0.5 - centerX
			offset := sqrtf(dx*dx+dy*dy) / max(spread, 1)
			color := sampleGradient(stops, clampFloat(offset, 0, 1))
			index := (y*width + x) * 4
			pixels[index] = color.R
			pixels[index+1] = color.G
			pixels[index+2] = color.B
			pixels[index+3] = color.A
		}
	}
	b.drawGeneratedImage(c, bounds, radii, alpha, width, height, pixels)
}

func (b RadialGradientBackground) drawGeneratedImage(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
	width, height int,
	pixels []byte,
) {
	image := NewImageFromRGBA(width, height, pixels)
	if image == nil {
		return
	}
	layerAlpha := b.Alpha
	if layerAlpha <= 0 {
		layerAlpha = 1
	}
	c.Save()
	ClipRoundRectRadii(c, bounds, radii)
	c.DrawImage(image, bounds, Paint{
		Color: RGBA(255, 255, 255, layerAlpha*alpha),
	})
	c.Restore()
}

// AngularGradientBackground sweeps a gradient around Center. StartAngle is in
// degrees and zero points along the positive horizontal axis.
type AngularGradientBackground struct {
	Center     Point
	StartAngle float32
	Stops      []GradientStop
	Alpha      float32
	Relative   bool
}

func (b AngularGradientBackground) drawBackground(c Canvas, bounds Rect, radius, alpha float32) {
	b.drawBackgroundWithRadii(c, bounds, UniformCornerRadii(radius), alpha)
}

func (b AngularGradientBackground) drawBackgroundWithRadii(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
) {
	if c == nil || len(b.Stops) == 0 || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	width := max(int(math.Ceil(float64(bounds.Width()))), 1)
	height := max(int(math.Ceil(float64(bounds.Height()))), 1)
	stops := sortedGradientStops(b.Stops)
	pixels := make([]byte, width*height*4)
	start := float64(b.StartAngle) * math.Pi / 180
	centerX, centerY := b.Center.X, b.Center.Y
	if b.Relative {
		centerX *= bounds.Width()
		centerY *= bounds.Height()
	}
	for y := 0; y < height; y++ {
		dy := float64(y) + 0.5 - float64(centerY)
		for x := 0; x < width; x++ {
			dx := float64(x) + 0.5 - float64(centerX)
			angle := math.Atan2(dy, dx) - start
			if angle < 0 {
				angle += 2 * math.Pi
			}
			offset := float32(angle / (2 * math.Pi))
			color := sampleGradient(stops, clampFloat(offset, 0, 1))
			index := (y*width + x) * 4
			pixels[index] = color.R
			pixels[index+1] = color.G
			pixels[index+2] = color.B
			pixels[index+3] = color.A
		}
	}
	RadialGradientBackground{Alpha: b.Alpha}.drawGeneratedImage(
		c, bounds, radii, alpha, width, height, pixels,
	)
}

func sortedGradientStops(input []GradientStop) []GradientStop {
	stops := append([]GradientStop(nil), input...)
	sort.SliceStable(stops, func(left, right int) bool {
		return stops[left].Offset < stops[right].Offset
	})
	return stops
}

func sampleGradient(stops []GradientStop, offset float32) Color {
	if len(stops) == 0 {
		return Transparent
	}
	if offset <= stops[0].Offset {
		return stops[0].Color
	}
	for index := 1; index < len(stops); index++ {
		if offset > stops[index].Offset {
			continue
		}
		span := stops[index].Offset - stops[index-1].Offset
		progress := float32(0)
		if span > 0 {
			progress = (offset - stops[index-1].Offset) / span
		}
		return mixColor(stops[index-1].Color, stops[index].Color, progress)
	}
	return stops[len(stops)-1].Color
}

func mixColor(from, to Color, progress float32) Color {
	progress = clampFloat(progress, 0, 1)
	return Color{
		R: uint8(float32(from.R)*(1-progress) + float32(to.R)*progress + 0.5),
		G: uint8(float32(from.G)*(1-progress) + float32(to.G)*progress + 0.5),
		B: uint8(float32(from.B)*(1-progress) + float32(to.B)*progress + 0.5),
		A: uint8(float32(from.A)*(1-progress) + float32(to.A)*progress + 0.5),
	}
}

func (b LinearGradientBackground) drawBackground(c Canvas, bounds Rect, radius, alpha float32) {
	b.drawBackgroundWithRadii(c, bounds, UniformCornerRadii(radius), alpha)
}

func (b LinearGradientBackground) drawBackgroundWithRadii(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
) {
	if c == nil || b.Gradient == nil {
		return
	}
	gradient := cloneGradient(b.Gradient)
	if b.Relative && gradient != nil {
		gradient.From = Point{
			X: bounds.Left + bounds.Width()*gradient.From.X,
			Y: bounds.Top + bounds.Height()*gradient.From.Y,
		}
		gradient.To = Point{
			X: bounds.Left + bounds.Width()*gradient.To.X,
			Y: bounds.Top + bounds.Height()*gradient.To.Y,
		}
	}
	c.Save()
	ClipRoundRectRadii(c, bounds, radii)
	if native, ok := c.(GradientCanvas); ok {
		native.DrawLinearGradient(bounds, gradient, alpha)
	} else {
		for index := range gradient.Stops {
			gradient.Stops[index].Color =
				gradient.Stops[index].Color.Alpha(alpha)
		}
		DrawLinearGradient(c, bounds, gradient)
	}
	c.Restore()
}

// ImageBackground paints a retained image with a selected fitting mode.
type ImageBackground struct {
	Image     *Image
	ScaleType ImageScaleType
	Repeat    bool
	Alpha     float32
	// Position aligns a non-repeating image. Each coordinate is normalized:
	// 0 is left/top, 0.5 is centered, and 1 is right/bottom.
	Position    Point
	PositionSet bool
	// Crop selects a normalized image rectangle. Zero uses the full image.
	Crop ImageCrop
}

// ImageCrop selects a normalized rectangle in an image. Right and Bottom are
// fractional coordinates in 0..1, not width and height.
type ImageCrop struct {
	Left, Top, Right, Bottom float32
}

func (c ImageCrop) isSet() bool {
	return c != (ImageCrop{})
}

// Valid reports whether the crop has a positive area inside the image.
func (c ImageCrop) Valid() bool {
	return c.Left >= 0 && c.Top >= 0 &&
		c.Right <= 1 && c.Bottom <= 1 &&
		c.Right > c.Left && c.Bottom > c.Top
}

func (b ImageBackground) drawBackground(c Canvas, bounds Rect, radius, alpha float32) {
	b.drawBackgroundWithRadii(c, bounds, UniformCornerRadii(radius), alpha)
}

func (b ImageBackground) drawBackgroundWithRadii(
	c Canvas,
	bounds Rect,
	radii CornerRadii,
	alpha float32,
) {
	source := b.Image
	if source != nil && b.Crop.isSet() {
		source = cropBackgroundImage(source, b.Crop)
	}
	if c == nil || source == nil || source.Width <= 0 || source.Height <= 0 ||
		bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	layerAlpha := b.Alpha
	if layerAlpha <= 0 {
		layerAlpha = 1
	}
	paint := Paint{Color: RGBA(255, 255, 255, layerAlpha*alpha)}
	c.Save()
	ClipRoundRectRadii(c, bounds, radii)
	if !b.Repeat {
		position := b.Position
		if !b.PositionSet {
			position = Point{X: 0.5, Y: 0.5}
		}
		c.DrawImage(
			source,
			backgroundImageRect(bounds, source, b.ScaleType, position),
			paint,
		)
		c.Restore()
		return
	}
	iw, ih := float32(source.Width), float32(source.Height)
	if b.ScaleType == ImageScaleFit || b.ScaleType == ImageScaleFill {
		scale := min(bounds.Width()/iw, bounds.Height()/ih)
		if b.ScaleType == ImageScaleFill {
			scale = max(bounds.Width()/iw, bounds.Height()/ih)
		}
		iw, ih = iw*scale, ih*scale
	}
	position := b.Position
	startX := bounds.Left - position.X*iw
	startY := bounds.Top - position.Y*ih
	for y := startY; y < bounds.Bottom; y += ih {
		for x := startX; x < bounds.Right; x += iw {
			c.DrawImage(source, Rect{Left: x, Top: y, Right: x + iw, Bottom: y + ih}, paint)
		}
	}
	c.Restore()
}

func cropBackgroundImage(source *Image, crop ImageCrop) *Image {
	if source == nil || source.Width <= 0 || source.Height <= 0 || !crop.Valid() {
		return source
	}
	left := int(math.Round(float64(crop.Left * float32(source.Width))))
	top := int(math.Round(float64(crop.Top * float32(source.Height))))
	right := int(math.Round(float64(crop.Right * float32(source.Width))))
	bottom := int(math.Round(float64(crop.Bottom * float32(source.Height))))
	left = clampInt(left, 0, source.Width-1)
	top = clampInt(top, 0, source.Height-1)
	right = clampInt(right, left+1, source.Width)
	bottom = clampInt(bottom, top+1, source.Height)
	width, height := right-left, bottom-top
	pixels := make([]byte, width*height*4)
	for y := 0; y < height; y++ {
		sourceStart := (top+y)*source.Width*4 + left*4
		destinationStart := y * width * 4
		copy(
			pixels[destinationStart:destinationStart+width*4],
			source.Pix[sourceStart:sourceStart+width*4],
		)
	}
	return NewImageFromRGBA(width, height, pixels)
}

func backgroundImageRect(
	bounds Rect,
	image *Image,
	scale ImageScaleType,
	position Point,
) Rect {
	if image == nil || image.Width <= 0 || image.Height <= 0 {
		return Rect{}
	}
	width, height := float32(image.Width), float32(image.Height)
	switch scale {
	case ImageScaleStretch:
		return positionedImageRect(bounds, bounds.Width(), bounds.Height(), position)
	case ImageScaleFill:
		factor := max(bounds.Width()/width, bounds.Height()/height)
		return positionedImageRect(bounds, width*factor, height*factor, position)
	case ImageScaleCenter:
		return positionedImageRect(bounds, width, height, position)
	default:
		factor := min(bounds.Width()/width, bounds.Height()/height)
		return positionedImageRect(bounds, width*factor, height*factor, position)
	}
}

func positionedImageRect(bounds Rect, width, height float32, position Point) Rect {
	x := clampFloat(position.X, 0, 1)
	y := clampFloat(position.Y, 0, 1)
	left := bounds.Left + (bounds.Width()-width)*x
	top := bounds.Top + (bounds.Height()-height)*y
	return Rect{Left: left, Top: top, Right: left + width, Bottom: top + height}
}

// BorderEdges describes independent border widths and colors.
type BorderEdges struct {
	Widths Insets
	Colors BorderColors
}

// BorderColors contains one retained color for each edge.
type BorderColors struct {
	Left, Top, Right, Bottom Color
}

// CornerRadii describes independent elliptical corner radii.
type CornerRadii struct {
	TopLeftX, TopLeftY         float32
	TopRightX, TopRightY       float32
	BottomRightX, BottomRightY float32
	BottomLeftX, BottomLeftY   float32
}

// UniformCornerRadii creates a box with a radius on every corner.
func UniformCornerRadii(radius float32) CornerRadii {
	radius = max(radius, 0)
	return CornerRadii{
		TopLeftX: radius, TopLeftY: radius,
		TopRightX: radius, TopRightY: radius,
		BottomRightX: radius, BottomRightY: radius,
		BottomLeftX: radius, BottomLeftY: radius,
	}
}

// BoxBorder describes independent side strokes and elliptical corners.
type BoxBorder struct {
	Edges     BorderEdges
	Radii     CornerRadii
	Outside   bool
	Dashed    bool
	LineStyle BorderLineStyle
	Dash, Gap float32
}

// BorderLineStyle selects solid, dashed, or dotted strokes.
type BorderLineStyle uint8

const (
	BorderSolid BorderLineStyle = iota
	BorderDashed
	BorderDotted
)

// Shadow describes one outer or inner shadow.
type Shadow struct {
	OffsetX, OffsetY float32
	Blur, Spread     float32
	Inset            bool
	Color            Color
}

// SurfaceResource is a declarative group of background layers, corners,
// borders, and shadows loaded from drawable/*.xml.
type SurfaceResource struct {
	Background      []BackgroundLayer
	CornerRadii     CornerRadii
	CornerRadiiSet  bool
	Border          *BoxBorder
	Shadows         []Shadow
	ContentFilters  []Filter
	BackdropFilters []Filter
}

// SetBackgroundLayers replaces the retained background layer list. Layers are
// painted in declaration order.
func (v *View) SetBackgroundLayers(layers ...BackgroundLayer) *View {
	if v == nil {
		return nil
	}
	v.backgroundLayers = v.backgroundLayers[:0]
	for _, layer := range layers {
		v.backgroundLayers = append(v.backgroundLayers, cloneBackgroundLayer(layer))
	}
	v.Invalidate()
	return v
}

func cloneBackgroundLayer(layer BackgroundLayer) BackgroundLayer {
	switch value := layer.(type) {
	case LinearGradientBackground:
		value.Gradient = cloneGradient(value.Gradient)
		return value
	case *LinearGradientBackground:
		if value == nil {
			return nil
		}
		cloned := *value
		cloned.Gradient = cloneGradient(value.Gradient)
		return cloned
	case RadialGradientBackground:
		value.Stops = append([]GradientStop(nil), value.Stops...)
		return value
	case *RadialGradientBackground:
		if value == nil {
			return nil
		}
		cloned := *value
		cloned.Stops = append([]GradientStop(nil), value.Stops...)
		return cloned
	case AngularGradientBackground:
		value.Stops = append([]GradientStop(nil), value.Stops...)
		return value
	case *AngularGradientBackground:
		if value == nil {
			return nil
		}
		cloned := *value
		cloned.Stops = append([]GradientStop(nil), value.Stops...)
		return cloned
	case ImageBackground:
		if value.Crop.isSet() {
			value.Image = cropBackgroundImage(value.Image, value.Crop)
			value.Crop = ImageCrop{}
		}
		return value
	case *ImageBackground:
		if value == nil {
			return nil
		}
		cloned := *value
		if cloned.Crop.isSet() {
			cloned.Image = cropBackgroundImage(cloned.Image, cloned.Crop)
			cloned.Crop = ImageCrop{}
		}
		return cloned
	case ColorBackground:
		return value
	case *ColorBackground:
		if value == nil {
			return nil
		}
		return *value
	default:
		return layer
	}
}

// SetBoxBorder replaces the uniform legacy border with independent edges and
// corners. A nil border restores the legacy border fields.
func (v *View) SetBoxBorder(border *BoxBorder) *View {
	if v == nil {
		return nil
	}
	if border == nil {
		v.boxBorder = nil
	} else {
		cloned := *border
		v.boxBorder = &cloned
	}
	v.Invalidate()
	return v
}

// SetCornerRadii sets independent elliptical corner radii for the View
// surface and descendants that inherit its clip.
func (v *View) SetCornerRadii(radii CornerRadii) *View {
	if v == nil {
		return nil
	}
	v.cornerRadii = radii
	v.cornerRadiiSet = true
	v.Invalidate()
	return v
}

func (v *View) resolvedCornerRadii() CornerRadii {
	if v == nil {
		return CornerRadii{}
	}
	radii := UniformCornerRadii(v.resolvedRadius())
	if v.cornerRadiiSet {
		radii = NormalizeCornerRadii(
			Rect{Right: v.measuredW, Bottom: v.measuredH},
			v.cornerRadii,
		)
	}
	return radii
}

// SetShadows replaces the retained explicit shadow list.
func (v *View) SetShadows(shadows ...Shadow) *View {
	if v == nil {
		return nil
	}
	compatible := len(shadows) == len(v.shadows)
	for index := 0; compatible && index < len(shadows); index++ {
		compatible = shadows[index].Inset == v.shadows[index].Inset
	}
	target := append([]Shadow(nil), shadows...)
	if compatible && v.startAutoSurfaceTransition(autoSurfaceChanges{
		shadows: true,
		value:   autoSurfaceTarget{shadows: target},
	}) {
		return v
	}
	v.shadows = append(v.shadows[:0], shadows...)
	v.Invalidate()
	return v
}

func (v *View) drawBackgroundLayers(c Canvas, bounds Rect, radius, alpha float32) bool {
	layers := v.resolvedBackgroundLayers()
	if v == nil || len(layers) == 0 {
		return false
	}
	radii := v.resolvedCornerRadii()
	for _, layer := range layers {
		if layer != nil {
			if rounded, ok := layer.(radiiBackgroundLayer); ok {
				rounded.drawBackgroundWithRadii(c, bounds, radii, alpha)
			} else {
				layer.drawBackground(c, bounds, radius, alpha)
			}
		}
	}
	return true
}

func (v *View) drawShadows(c Canvas, bounds Rect, radius, alpha float32) {
	shadows := v.resolvedShadows()
	if v == nil || c == nil || len(shadows) == 0 {
		return
	}
	for _, shadow := range shadows {
		if shadow.Inset {
			continue
		}
		blur := max(shadow.Blur, 0)
		spread := max(shadow.Spread, 0)
		levels := clampInt(int(math.Ceil(float64(blur))), 1, 24)
		color := shadow.Color.Alpha(alpha)
		if color.A == 0 {
			continue
		}
		sourceAlpha := color.A
		for level := levels; level >= 1; level-- {
			expanded := float32(level) * blur / float32(levels)
			rect := bounds.Inflate(expanded + spread)
			rect.Left += shadow.OffsetX
			rect.Right += shadow.OffsetX
			rect.Top += shadow.OffsetY
			rect.Bottom += shadow.OffsetY
			layer := color
			layer.A = max(uint8(float32(sourceAlpha)/float32(levels)*1.5), 1)
			c.DrawRoundRect(rect, radius+expanded+spread, Paint{Color: layer})
		}
	}
}

func (v *View) drawInsetShadows(c Canvas, bounds Rect, radius, alpha float32) {
	shadows := v.resolvedShadows()
	if v == nil || c == nil || len(shadows) == 0 {
		return
	}
	c.Save()
	if radius > 0 {
		c.ClipRoundRect(bounds, radius)
	}
	for _, shadow := range shadows {
		if !shadow.Inset {
			continue
		}
		color := shadow.Color.Alpha(alpha)
		if color.A == 0 {
			continue
		}
		width := max(shadow.Blur+shadow.Spread, 1) * 2
		rect := bounds.Inflate(-width / 2)
		rect.Left += shadow.OffsetX
		rect.Right += shadow.OffsetX
		rect.Top += shadow.OffsetY
		rect.Bottom += shadow.OffsetY
		c.DrawRoundRect(rect, max(radius-width/2, 0), Paint{
			Color: color, StrokeWidth: width,
		})
	}
	c.Restore()
}

func (v *View) drawBoxBorder(c Canvas, bounds Rect, alpha float32) {
	border := v.resolvedBoxBorder()
	if border == nil || c == nil {
		return
	}
	widths := border.Edges.Widths
	if widths == (Insets{}) {
		return
	}
	if border.Outside {
		v.drawOutsideBoxBorder(c, bounds, alpha, border)
		return
	}
	radius := maxRadius(border.Radii)
	c.Save()
	if radius > 0 {
		c.ClipRoundRect(bounds, radius)
	}
	style := border.LineStyle
	if border.Dashed && style == BorderSolid {
		style = BorderDashed
	}
	drawEdge := func(
		width float32,
		color Color,
		horizontal bool,
		start, end, position float32,
	) {
		color = color.Alpha(alpha)
		if width <= 0 || color.A == 0 {
			return
		}
		if style == BorderSolid {
			if horizontal {
				c.DrawRect(Rect{
					Left: start, Top: position, Right: end, Bottom: position + width,
				}, Paint{Color: color})
			} else {
				c.DrawRect(Rect{
					Left: position, Top: start, Right: position + width, Bottom: end,
				}, Paint{Color: color})
			}
			return
		}
		dash, gap := border.Dash, border.Gap
		if style == BorderDotted {
			dash, gap = width, max(width, gap)
		} else if dash <= 0 {
			dash, gap = 4, 4
		}
		if gap <= 0 {
			gap = max(dash/2, 1)
		}
		for cursor := start; cursor < end; cursor += dash + gap {
			stop := min(cursor+dash, end)
			if horizontal {
				c.DrawRect(Rect{
					Left: cursor, Top: position,
					Right: stop, Bottom: position + width,
				}, Paint{Color: color})
			} else {
				c.DrawRect(Rect{
					Left: position, Top: cursor,
					Right: position + width, Bottom: stop,
				}, Paint{Color: color})
			}
		}
	}
	drawEdge(
		widths.Top, border.Edges.Colors.Top, true,
		bounds.Left, bounds.Right, bounds.Top,
	)
	drawEdge(
		widths.Bottom, border.Edges.Colors.Bottom, true,
		bounds.Left, bounds.Right, bounds.Bottom-widths.Bottom,
	)
	drawEdge(
		widths.Left, border.Edges.Colors.Left, false,
		bounds.Top, bounds.Bottom, bounds.Left,
	)
	drawEdge(
		widths.Right, border.Edges.Colors.Right, false,
		bounds.Top, bounds.Bottom, bounds.Right-widths.Right,
	)
	c.Restore()
}

func (v *View) drawOutsideBoxBorder(
	c Canvas,
	bounds Rect,
	alpha float32,
	border *BoxBorder,
) {
	if c == nil || border == nil {
		return
	}
	widths := border.Edges.Widths
	style := border.LineStyle
	if border.Dashed && style == BorderSolid {
		style = BorderDashed
	}
	if style == BorderSolid &&
		widths.Left > 0 &&
		widths.Left == widths.Top &&
		widths.Top == widths.Right &&
		widths.Right == widths.Bottom &&
		border.Edges.Colors.Left == border.Edges.Colors.Top &&
		border.Edges.Colors.Top == border.Edges.Colors.Right &&
		border.Edges.Colors.Right == border.Edges.Colors.Bottom {
		width := widths.Top
		half := width / 2
		stroke := bounds.Inflate(half)
		radii := inflateCornerRadii(border.Radii, half, half)
		DrawRoundRectRadii(c, stroke, radii, Paint{
			Color:       border.Edges.Colors.Top.Alpha(alpha),
			StrokeWidth: width,
		})
		return
	}

	outer := Rect{
		Left:   bounds.Left - widths.Left,
		Top:    bounds.Top - widths.Top,
		Right:  bounds.Right + widths.Right,
		Bottom: bounds.Bottom + widths.Bottom,
	}
	outerRadii := CornerRadii{
		TopLeftX:     border.Radii.TopLeftX + widths.Left,
		TopLeftY:     border.Radii.TopLeftY + widths.Top,
		TopRightX:    border.Radii.TopRightX + widths.Right,
		TopRightY:    border.Radii.TopRightY + widths.Top,
		BottomRightX: border.Radii.BottomRightX + widths.Right,
		BottomRightY: border.Radii.BottomRightY + widths.Bottom,
		BottomLeftX:  border.Radii.BottomLeftX + widths.Left,
		BottomLeftY:  border.Radii.BottomLeftY + widths.Bottom,
	}
	c.Save()
	if maxRadius(outerRadii) > 0 {
		ClipRoundRectRadii(c, outer, outerRadii)
	} else {
		c.ClipRect(outer)
	}
	drawEdge := func(
		width float32,
		color Color,
		horizontal bool,
		start, end, position float32,
	) {
		color = color.Alpha(alpha)
		if width <= 0 || color.A == 0 {
			return
		}
		if style == BorderSolid {
			if horizontal {
				c.DrawRect(Rect{
					Left: start, Top: position, Right: end, Bottom: position + width,
				}, Paint{Color: color})
			} else {
				c.DrawRect(Rect{
					Left: position, Top: start, Right: position + width, Bottom: end,
				}, Paint{Color: color})
			}
			return
		}
		dash, gap := border.Dash, border.Gap
		if style == BorderDotted {
			dash, gap = width, max(width, gap)
		} else if dash <= 0 {
			dash, gap = 4, 4
		}
		if gap <= 0 {
			gap = max(dash/2, 1)
		}
		for cursor := start; cursor < end; cursor += dash + gap {
			stop := min(cursor+dash, end)
			if horizontal {
				c.DrawRect(Rect{
					Left: cursor, Top: position,
					Right: stop, Bottom: position + width,
				}, Paint{Color: color})
			} else {
				c.DrawRect(Rect{
					Left: position, Top: cursor,
					Right: position + width, Bottom: stop,
				}, Paint{Color: color})
			}
		}
	}
	drawEdge(widths.Top, border.Edges.Colors.Top, true, outer.Left, outer.Right, outer.Top)
	drawEdge(widths.Bottom, border.Edges.Colors.Bottom, true, outer.Left, outer.Right, bounds.Bottom)
	drawEdge(widths.Left, border.Edges.Colors.Left, false, outer.Top, outer.Bottom, outer.Left)
	drawEdge(widths.Right, border.Edges.Colors.Right, false, outer.Top, outer.Bottom, bounds.Right)
	c.Restore()
}

func inflateCornerRadii(radii CornerRadii, horizontal, vertical float32) CornerRadii {
	radii.TopLeftX += horizontal
	radii.TopRightX += horizontal
	radii.BottomRightX += horizontal
	radii.BottomLeftX += horizontal
	radii.TopLeftY += vertical
	radii.TopRightY += vertical
	radii.BottomRightY += vertical
	radii.BottomLeftY += vertical
	return radii
}

func outsideBorderOverflow(border *BoxBorder) float32 {
	if border == nil || !border.Outside {
		return 0
	}
	return max(
		max(border.Edges.Widths.Left, border.Edges.Widths.Top),
		max(border.Edges.Widths.Right, border.Edges.Widths.Bottom),
	)
}

func maxRadius(radii CornerRadii) float32 {
	return max(
		max(radii.TopLeftX, radii.TopLeftY),
		max(
			max(radii.TopRightX, radii.TopRightY),
			max(
				max(radii.BottomRightX, radii.BottomRightY),
				max(radii.BottomLeftX, radii.BottomLeftY),
			),
		),
	)
}

func shadowOverflow(shadows []Shadow) float32 {
	overflow := float32(0)
	for _, shadow := range shadows {
		if !shadow.Inset {
			overflow = max(
				overflow,
				max(absf(shadow.OffsetX), absf(shadow.OffsetY))+
					max(shadow.Blur, 0)+max(shadow.Spread, 0),
			)
		}
	}
	return overflow
}
