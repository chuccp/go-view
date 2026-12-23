package view

// StateTransform describes the state-dependent visual transform applied while
// a SurfaceStyle is active. Zero ScaleX and ScaleY mean 1. Alpha is inherited
// from the View transform unless SetAlpha is true; TransformOrigin is inherited
// unless SetOrigin is true.
type StateTransform struct {
	TranslationX float32
	TranslationY float32
	ScaleX       float32
	ScaleY       float32
	Rotation     float32
	Alpha        float32
	SetAlpha     bool
	// TransformOriginX and TransformOriginY are normalized to the View bounds.
	TransformOriginX float32
	TransformOriginY float32
	SetOrigin        bool
}

func (t *StateTransform) resolve(base ViewTransform) ViewTransform {
	if t == nil {
		return base
	}
	result := base
	result.TranslationX = t.TranslationX
	result.TranslationY = t.TranslationY
	result.ScaleX, result.ScaleY = t.ScaleX, t.ScaleY
	if result.ScaleX == 0 {
		result.ScaleX = 1
	}
	if result.ScaleY == 0 {
		result.ScaleY = 1
	}
	result.Rotation = t.Rotation
	if t.SetAlpha {
		result.Alpha = clampUnit(t.Alpha)
	}
	if t.SetOrigin {
		result.TransformOriginX = clampUnit(t.TransformOriginX)
		result.TransformOriginY = clampUnit(t.TransformOriginY)
	}
	return result.normalized()
}

func cloneStateTransform(t *StateTransform) *StateTransform {
	if t == nil {
		return nil
	}
	cloned := *t
	return &cloned
}

func mixStateTransform(from, to *StateTransform, t float32) *StateTransform {
	if from == nil || to == nil {
		return cloneStateTransform(to)
	}
	if t <= 0 {
		return cloneStateTransform(from)
	}
	if t >= 1 {
		return cloneStateTransform(to)
	}
	mix := func(a, b float32) float32 { return a + (b-a)*t }
	result := *to
	result.TranslationX = mix(from.TranslationX, to.TranslationX)
	result.TranslationY = mix(from.TranslationY, to.TranslationY)
	result.ScaleX = mix(normalizeStateScale(from.ScaleX), normalizeStateScale(to.ScaleX))
	result.ScaleY = mix(normalizeStateScale(from.ScaleY), normalizeStateScale(to.ScaleY))
	result.Rotation = mix(from.Rotation, to.Rotation)
	if from.SetAlpha || to.SetAlpha {
		fromAlpha, toAlpha := float32(1), float32(1)
		if from.SetAlpha {
			fromAlpha = from.Alpha
		}
		if to.SetAlpha {
			toAlpha = to.Alpha
		}
		result.Alpha = clampUnit(mix(fromAlpha, toAlpha))
		result.SetAlpha = true
	}
	if from.SetOrigin || to.SetOrigin {
		fromX, fromY := from.TransformOriginX, from.TransformOriginY
		toX, toY := to.TransformOriginX, to.TransformOriginY
		if !from.SetOrigin {
			fromX, fromY = toX, toY
		}
		if !to.SetOrigin {
			toX, toY = fromX, fromY
		}
		result.TransformOriginX = mix(fromX, toX)
		result.TransformOriginY = mix(fromY, toY)
		result.SetOrigin = true
	}
	return &result
}

func normalizeStateScale(value float32) float32 {
	if value == 0 {
		return 1
	}
	return value
}

// StateLayout lists the explicit layout properties allowed to change with a
// visual state. Unset widths/heights and nil margins/padding inherit the View's
// regular layout. Layout values participate in the transition and request a
// relayout on every changed frame; visual transforms should be preferred when
// the same motion can be expressed without layout.
type StateLayout struct {
	Width, Height Length
	Margins       *Insets
	Padding       *Insets
}

func cloneStateLayout(layout *StateLayout) *StateLayout {
	if layout == nil {
		return nil
	}
	cloned := *layout
	if layout.Margins != nil {
		margins := *layout.Margins
		cloned.Margins = &margins
	}
	if layout.Padding != nil {
		padding := *layout.Padding
		cloned.Padding = &padding
	}
	return &cloned
}

func mixStateLength(from, to Length, t float32) Length {
	if !from.isSet() || !to.isSet() || from.Unit != to.Unit {
		return to
	}
	return Length{
		Value: from.Value + (to.Value-from.Value)*t,
		Unit:  to.Unit,
	}
}

func mixStateInsets(from, to Insets, t float32) Insets {
	mix := func(a, b float32) float32 { return a + (b-a)*t }
	return Insets{
		Left:   mix(from.Left, to.Left),
		Top:    mix(from.Top, to.Top),
		Right:  mix(from.Right, to.Right),
		Bottom: mix(from.Bottom, to.Bottom),
	}
}

func mixStateLayout(from, to *StateLayout, t float32) *StateLayout {
	if from == nil || to == nil {
		return cloneStateLayout(to)
	}
	if t <= 0 {
		return cloneStateLayout(from)
	}
	if t >= 1 {
		return cloneStateLayout(to)
	}
	result := cloneStateLayout(to)
	result.Width = mixStateLength(from.Width, to.Width, t)
	result.Height = mixStateLength(from.Height, to.Height, t)
	if from.Margins != nil && to.Margins != nil {
		mixed := mixStateInsets(*from.Margins, *to.Margins, t)
		result.Margins = &mixed
	}
	if from.Padding != nil && to.Padding != nil {
		mixed := mixStateInsets(*from.Padding, *to.Padding, t)
		result.Padding = &mixed
	}
	return result
}

func stateLayoutEqual(left, right *StateLayout) bool {
	if left == nil || right == nil {
		return left == right
	}
	if left.Width != right.Width || left.Height != right.Height {
		return false
	}
	if (left.Margins == nil) != (right.Margins == nil) ||
		(left.Padding == nil) != (right.Padding == nil) {
		return false
	}
	if left.Margins != nil && *left.Margins != *right.Margins {
		return false
	}
	if left.Padding != nil && *left.Padding != *right.Padding {
		return false
	}
	return true
}

func stateTransformEqual(left, right *StateTransform) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func cloneGradientStops(stops []GradientStop) []GradientStop {
	return append([]GradientStop(nil), stops...)
}

func mixGradientStops(from, to []GradientStop, t float32) ([]GradientStop, bool) {
	if len(from) != len(to) {
		return cloneGradientStops(to), false
	}
	result := make([]GradientStop, len(to))
	for index := range to {
		result[index] = GradientStop{
			Offset: from[index].Offset + (to[index].Offset-from[index].Offset)*t,
			Color:  from[index].Color.Mix(to[index].Color, t),
		}
	}
	return result, true
}

func mixBackgroundLayer(from, to BackgroundLayer, t float32) BackgroundLayer {
	switch target := to.(type) {
	case ColorBackground:
		if source, ok := from.(ColorBackground); ok {
			target.Color = source.Color.Mix(target.Color, t)
			return target
		}
	case *ColorBackground:
		if target == nil {
			return to
		}
		if source, ok := from.(*ColorBackground); ok && source != nil {
			target.Color = source.Color.Mix(target.Color, t)
			return target
		}
	case LinearGradientBackground:
		source, ok := from.(LinearGradientBackground)
		if !ok || source.Relative != target.Relative || source.Gradient == nil || target.Gradient == nil {
			return cloneBackgroundLayer(to)
		}
		stops, ok := mixGradientStops(source.Gradient.Stops, target.Gradient.Stops, t)
		if !ok {
			return cloneBackgroundLayer(to)
		}
		target.Gradient = &LinearGradient{
			From: Point{
				X: source.Gradient.From.X + (target.Gradient.From.X-source.Gradient.From.X)*t,
				Y: source.Gradient.From.Y + (target.Gradient.From.Y-source.Gradient.From.Y)*t,
			},
			To: Point{
				X: source.Gradient.To.X + (target.Gradient.To.X-source.Gradient.To.X)*t,
				Y: source.Gradient.To.Y + (target.Gradient.To.Y-source.Gradient.To.Y)*t,
			},
			Stops: stops,
		}
		return target
	case *LinearGradientBackground:
		if target == nil {
			return to
		}
		if source, ok := from.(*LinearGradientBackground); ok && source != nil {
			mixed := mixBackgroundLayer(*source, *target, t)
			value := mixed.(LinearGradientBackground)
			return &value
		}
	case RadialGradientBackground:
		source, ok := from.(RadialGradientBackground)
		if !ok || source.Relative != target.Relative {
			return cloneBackgroundLayer(to)
		}
		stops, ok := mixGradientStops(source.Stops, target.Stops, t)
		if !ok {
			return cloneBackgroundLayer(to)
		}
		target.Center = Point{
			X: source.Center.X + (target.Center.X-source.Center.X)*t,
			Y: source.Center.Y + (target.Center.Y-source.Center.Y)*t,
		}
		target.Radius = source.Radius + (target.Radius-source.Radius)*t
		target.Alpha = source.Alpha + (target.Alpha-source.Alpha)*t
		target.Stops = stops
		return target
	case *RadialGradientBackground:
		if target == nil {
			return to
		}
		if source, ok := from.(*RadialGradientBackground); ok && source != nil {
			mixed := mixBackgroundLayer(*source, *target, t)
			value := mixed.(RadialGradientBackground)
			return &value
		}
	case AngularGradientBackground:
		source, ok := from.(AngularGradientBackground)
		if !ok || source.Relative != target.Relative {
			return cloneBackgroundLayer(to)
		}
		stops, ok := mixGradientStops(source.Stops, target.Stops, t)
		if !ok {
			return cloneBackgroundLayer(to)
		}
		target.Center = Point{
			X: source.Center.X + (target.Center.X-source.Center.X)*t,
			Y: source.Center.Y + (target.Center.Y-source.Center.Y)*t,
		}
		target.StartAngle = source.StartAngle + (target.StartAngle-source.StartAngle)*t
		target.Alpha = source.Alpha + (target.Alpha-source.Alpha)*t
		target.Stops = stops
		return target
	case *AngularGradientBackground:
		if target == nil {
			return to
		}
		if source, ok := from.(*AngularGradientBackground); ok && source != nil {
			mixed := mixBackgroundLayer(*source, *target, t)
			value := mixed.(AngularGradientBackground)
			return &value
		}
	case ImageBackground:
		source, ok := from.(ImageBackground)
		if !ok || source.Image != target.Image ||
			source.ScaleType != target.ScaleType || source.Repeat != target.Repeat ||
			source.PositionSet != target.PositionSet {
			return cloneBackgroundLayer(to)
		}
		target.Alpha = source.Alpha + (target.Alpha-source.Alpha)*t
		target.Position = Point{
			X: source.Position.X + (target.Position.X-source.Position.X)*t,
			Y: source.Position.Y + (target.Position.Y-source.Position.Y)*t,
		}
		return target
	case *ImageBackground:
		if target == nil {
			return to
		}
		if source, ok := from.(*ImageBackground); ok && source != nil {
			mixed := mixBackgroundLayer(*source, *target, t)
			value := mixed.(ImageBackground)
			return &value
		}
	}
	return cloneBackgroundLayer(to)
}

func mixBackgroundLayers(from, to []BackgroundLayer, t float32) []BackgroundLayer {
	if len(from) != len(to) {
		result := make([]BackgroundLayer, 0, len(to))
		for _, layer := range to {
			result = append(result, cloneBackgroundLayer(layer))
		}
		return result
	}
	result := make([]BackgroundLayer, 0, len(to))
	for index := range to {
		if from[index] == nil || to[index] == nil {
			result = append(result, cloneBackgroundLayer(to[index]))
			continue
		}
		result = append(result, mixBackgroundLayer(from[index], to[index], t))
	}
	return result
}

func backgroundLayersEqual(left, right []BackgroundLayer) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !backgroundLayerEqual(left[index], right[index]) {
			return false
		}
	}
	return true
}

func backgroundLayerEqual(left, right BackgroundLayer) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	switch a := left.(type) {
	case ColorBackground:
		b, ok := right.(ColorBackground)
		return ok && a == b
	case *ColorBackground:
		b, ok := right.(*ColorBackground)
		return ok && (a == b || (a != nil && b != nil && *a == *b))
	case LinearGradientBackground:
		b, ok := right.(LinearGradientBackground)
		return ok && a.Relative == b.Relative && gradientEqual(a.Gradient, b.Gradient)
	case *LinearGradientBackground:
		b, ok := right.(*LinearGradientBackground)
		if !ok || a == nil || b == nil {
			return ok && a == b
		}
		return a.Relative == b.Relative && gradientEqual(a.Gradient, b.Gradient)
	case RadialGradientBackground:
		b, ok := right.(RadialGradientBackground)
		return ok && a.Center == b.Center && a.Radius == b.Radius &&
			a.Alpha == b.Alpha && a.Relative == b.Relative &&
			gradientStopsEqual(a.Stops, b.Stops)
	case *RadialGradientBackground:
		b, ok := right.(*RadialGradientBackground)
		if !ok || a == nil || b == nil {
			return ok && a == b
		}
		return a.Center == b.Center && a.Radius == b.Radius &&
			a.Alpha == b.Alpha && a.Relative == b.Relative &&
			gradientStopsEqual(a.Stops, b.Stops)
	case AngularGradientBackground:
		b, ok := right.(AngularGradientBackground)
		return ok && a.Center == b.Center && a.StartAngle == b.StartAngle &&
			a.Alpha == b.Alpha && a.Relative == b.Relative &&
			gradientStopsEqual(a.Stops, b.Stops)
	case *AngularGradientBackground:
		b, ok := right.(*AngularGradientBackground)
		if !ok || a == nil || b == nil {
			return ok && a == b
		}
		return a.Center == b.Center && a.StartAngle == b.StartAngle &&
			a.Alpha == b.Alpha && a.Relative == b.Relative &&
			gradientStopsEqual(a.Stops, b.Stops)
	case ImageBackground:
		b, ok := right.(ImageBackground)
		return ok && a.Image == b.Image && a.ScaleType == b.ScaleType &&
			a.Repeat == b.Repeat && a.Alpha == b.Alpha &&
			a.Position == b.Position && a.PositionSet == b.PositionSet &&
			a.Crop == b.Crop
	case *ImageBackground:
		b, ok := right.(*ImageBackground)
		if !ok || a == nil || b == nil {
			return ok && a == b
		}
		return a.Image == b.Image && a.ScaleType == b.ScaleType &&
			a.Repeat == b.Repeat && a.Alpha == b.Alpha &&
			a.Position == b.Position && a.PositionSet == b.PositionSet &&
			a.Crop == b.Crop
	default:
		return left == right
	}
}

func gradientEqual(left, right *LinearGradient) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.From == right.From && left.To == right.To &&
		gradientStopsEqual(left.Stops, right.Stops)
}

func gradientStopsEqual(left, right []GradientStop) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func boxBorderEqual(left, right *BoxBorder) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func mixBoxBorder(from, to *BoxBorder, t float32) *BoxBorder {
	if from == nil || to == nil {
		return cloneBoxBorder(to)
	}
	if t <= 0 {
		return cloneBoxBorder(from)
	}
	if t >= 1 {
		return cloneBoxBorder(to)
	}
	mix := func(a, b float32) float32 { return a + (b-a)*t }
	result := *to
	result.Edges.Widths = mixStateInsets(from.Edges.Widths, to.Edges.Widths, t)
	result.Edges.Colors = BorderColors{
		Left:   from.Edges.Colors.Left.Mix(to.Edges.Colors.Left, t),
		Top:    from.Edges.Colors.Top.Mix(to.Edges.Colors.Top, t),
		Right:  from.Edges.Colors.Right.Mix(to.Edges.Colors.Right, t),
		Bottom: from.Edges.Colors.Bottom.Mix(to.Edges.Colors.Bottom, t),
	}
	result.Radii = CornerRadii{
		TopLeftX:     mix(from.Radii.TopLeftX, to.Radii.TopLeftX),
		TopLeftY:     mix(from.Radii.TopLeftY, to.Radii.TopLeftY),
		TopRightX:    mix(from.Radii.TopRightX, to.Radii.TopRightX),
		TopRightY:    mix(from.Radii.TopRightY, to.Radii.TopRightY),
		BottomRightX: mix(from.Radii.BottomRightX, to.Radii.BottomRightX),
		BottomRightY: mix(from.Radii.BottomRightY, to.Radii.BottomRightY),
		BottomLeftX:  mix(from.Radii.BottomLeftX, to.Radii.BottomLeftX),
		BottomLeftY:  mix(from.Radii.BottomLeftY, to.Radii.BottomLeftY),
	}
	result.Dash = mix(from.Dash, to.Dash)
	result.Gap = mix(from.Gap, to.Gap)
	return &result
}

func mixShadows(from, to []Shadow, t float32) []Shadow {
	result := append([]Shadow(nil), to...)
	if len(from) != len(to) {
		return result
	}
	for index := range to {
		if from[index].Inset != to[index].Inset {
			continue
		}
		result[index].OffsetX = from[index].OffsetX + (to[index].OffsetX-from[index].OffsetX)*t
		result[index].OffsetY = from[index].OffsetY + (to[index].OffsetY-from[index].OffsetY)*t
		result[index].Blur = from[index].Blur + (to[index].Blur-from[index].Blur)*t
		result[index].Spread = from[index].Spread + (to[index].Spread-from[index].Spread)*t
		result[index].Color = from[index].Color.Mix(to[index].Color, t)
	}
	return result
}

func shadowsEqual(left, right []Shadow) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func mixFilters(from, to []Filter, t float32) []Filter {
	result := append([]Filter(nil), to...)
	if len(from) != len(to) {
		return result
	}
	for index := range to {
		result[index] = Filter{
			Blur:       from[index].Blur + (to[index].Blur-from[index].Blur)*t,
			Brightness: from[index].Brightness + (to[index].Brightness-from[index].Brightness)*t,
			Contrast:   from[index].Contrast + (to[index].Contrast-from[index].Contrast)*t,
			Saturation: from[index].Saturation + (to[index].Saturation-from[index].Saturation)*t,
			Grayscale:  from[index].Grayscale + (to[index].Grayscale-from[index].Grayscale)*t,
			Sepia:      from[index].Sepia + (to[index].Sepia-from[index].Sepia)*t,
			HueRotate:  from[index].HueRotate + (to[index].HueRotate-from[index].HueRotate)*t,
		}.Normalize()
	}
	return result
}

func filtersEqual(left, right []Filter) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func mixSurfaceStyle(a, b SurfaceStyle, t float32) SurfaceStyle {
	if t <= 0 {
		return cloneSurfaceStyle(a)
	}
	if t >= 1 {
		return cloneSurfaceStyle(b)
	}
	mix := func(x, y float32) float32 { return x + (y-x)*t }
	result := SurfaceStyle{
		Fill:             a.Fill.Mix(b.Fill, t),
		Text:             a.Text.Mix(b.Text, t),
		Border:           a.Border.Mix(b.Border, t),
		BorderWidth:      mix(a.BorderWidth, b.BorderWidth),
		Radius:           mix(a.Radius, b.Radius),
		Elevation:        mix(a.Elevation, b.Elevation),
		BoxBorder:        mixBoxBorder(a.BoxBorder, b.BoxBorder, t),
		Transform:        mixStateTransform(a.Transform, b.Transform, t),
		Layout:           mixStateLayout(a.Layout, b.Layout, t),
		ContentFilters:   mixFilters(a.ContentFilters, b.ContentFilters, t),
		BackdropFilters:  mixFilters(a.BackdropFilters, b.BackdropFilters, t),
		Shadows:          mixShadows(a.Shadows, b.Shadows, t),
		BackgroundLayers: mixBackgroundLayers(a.BackgroundLayers, b.BackgroundLayers, t),
	}
	if a.ContentFilters == nil {
		result.ContentFilters = nil
	}
	if a.BackdropFilters == nil {
		result.BackdropFilters = nil
	}
	if a.Shadows == nil {
		result.Shadows = nil
	}
	if a.BackgroundLayers == nil {
		result.BackgroundLayers = nil
	}
	return result
}

func cloneSurfaceStyle(style SurfaceStyle) SurfaceStyle {
	cloned := style
	if style.ContentFilters != nil {
		cloned.ContentFilters = append([]Filter(nil), style.ContentFilters...)
	}
	if style.BackdropFilters != nil {
		cloned.BackdropFilters = append([]Filter(nil), style.BackdropFilters...)
	}
	if style.Shadows != nil {
		cloned.Shadows = append([]Shadow(nil), style.Shadows...)
	}
	if style.BackgroundLayers != nil {
		cloned.BackgroundLayers = make([]BackgroundLayer, 0, len(style.BackgroundLayers))
		for _, layer := range style.BackgroundLayers {
			cloned.BackgroundLayers = append(cloned.BackgroundLayers, cloneBackgroundLayer(layer))
		}
	}
	cloned.BoxBorder = cloneBoxBorder(style.BoxBorder)
	cloned.Transform = cloneStateTransform(style.Transform)
	cloned.Layout = cloneStateLayout(style.Layout)
	return cloned
}

func surfaceStyleEqual(left, right SurfaceStyle) bool {
	return left.Fill == right.Fill &&
		left.Text == right.Text &&
		left.Border == right.Border &&
		left.BorderWidth == right.BorderWidth &&
		left.Radius == right.Radius &&
		left.Elevation == right.Elevation &&
		boxBorderEqual(left.BoxBorder, right.BoxBorder) &&
		stateTransformEqual(left.Transform, right.Transform) &&
		stateLayoutEqual(left.Layout, right.Layout) &&
		filtersEqual(left.ContentFilters, right.ContentFilters) &&
		filtersEqual(left.BackdropFilters, right.BackdropFilters) &&
		shadowsEqual(left.Shadows, right.Shadows) &&
		backgroundLayersEqual(left.BackgroundLayers, right.BackgroundLayers)
}
