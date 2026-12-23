package view

// LengthUnit selects how a Length is resolved.
type LengthUnit uint8

const (
	// LengthUnset keeps the legacy DIP field on View or LayoutParams.
	LengthUnset LengthUnit = iota
	// LengthDIP is a density-independent pixel length.
	LengthDIP
	// LengthPercent is relative to the containing content area on the same axis.
	LengthPercent
	// LengthWindowWidth is a percentage of the Window client width.
	LengthWindowWidth
	// LengthWindowHeight is a percentage of the Window client height.
	LengthWindowHeight
)

// Length is a retained layout value. Percentages and Window-relative values
// are resolved during the layout pass against current constraints.
type Length struct {
	Value float32
	Unit  LengthUnit
}

// DIP returns a density-independent pixel length.
func DIP(value float32) Length {
	return Length{Value: max(value, 0), Unit: LengthDIP}
}

// Percent returns a percentage of the containing content area on the same
// axis. For example Percent(50) resolves to half of the available width or
// height.
func Percent(percent float32) Length {
	return Length{Value: max(percent, 0), Unit: LengthPercent}
}

// WindowWidthPercent returns a percentage of the Window client width.
func WindowWidthPercent(percent float32) Length {
	return Length{Value: max(percent, 0), Unit: LengthWindowWidth}
}

// WindowHeightPercent returns a percentage of the Window client height.
func WindowHeightPercent(percent float32) Length {
	return Length{Value: max(percent, 0), Unit: LengthWindowHeight}
}

// Resolve converts a set Length to DIPs. available is the containing content
// area on the relevant axis. The second result is false for an unset or invalid
// Length.
func (l Length) Resolve(available, windowWidth, windowHeight float32) (float32, bool) {
	available = max(available, 0)
	switch l.Unit {
	case LengthDIP:
		return max(l.Value, 0), true
	case LengthPercent:
		return available * max(l.Value, 0) / 100, true
	case LengthWindowWidth:
		return max(windowWidth, 0) * max(l.Value, 0) / 100, true
	case LengthWindowHeight:
		return max(windowHeight, 0) * max(l.Value, 0) / 100, true
	default:
		return 0, false
	}
}

func (l Length) isSet() bool {
	return l.Unit >= LengthDIP && l.Unit <= LengthWindowHeight
}

// SetLayoutWidth replaces the child's requested width with a retained Length.
func (v *View) SetLayoutWidth(length Length) *View {
	if v == nil {
		return nil
	}
	v.lp.Width = WrapContent
	v.lp.WidthLength = length
	v.RequestLayout()
	return v
}

// SetLayoutHeight replaces the child's requested height with a retained Length.
func (v *View) SetLayoutHeight(length Length) *View {
	if v == nil {
		return nil
	}
	v.lp.Height = WrapContent
	v.lp.HeightLength = length
	v.RequestLayout()
	return v
}

// SetLayoutSize sets both requested dimensions with retained Lengths.
func (v *View) SetLayoutSize(width, height Length) *View {
	if v == nil {
		return nil
	}
	v.lp.Width, v.lp.Height = WrapContent, WrapContent
	v.lp.WidthLength, v.lp.HeightLength = width, height
	v.RequestLayout()
	return v
}

// SetMaximumWidth sets the largest full width in DIPs. A non-positive value
// clears the maximum.
func (v *View) SetMaximumWidth(dp float32) *View {
	if v == nil {
		return nil
	}
	v.maxWidth = max(dp, 0)
	v.maxWidthLength = Length{}
	v.RequestLayout()
	return v
}

// SetMaximumWidthLength sets the largest full width with a retained Length.
func (v *View) SetMaximumWidthLength(length Length) *View {
	if v == nil {
		return nil
	}
	v.maxWidth = 0
	v.maxWidthLength = length
	v.RequestLayout()
	return v
}

// SetMaximumHeight sets the largest full height in DIPs. A non-positive value
// clears the maximum.
func (v *View) SetMaximumHeight(dp float32) *View {
	if v == nil {
		return nil
	}
	v.maxHeight = max(dp, 0)
	v.maxHeightLength = Length{}
	v.RequestLayout()
	return v
}

// SetMaximumHeightLength sets the largest full height with a retained Length.
func (v *View) SetMaximumHeightLength(length Length) *View {
	if v == nil {
		return nil
	}
	v.maxHeight = 0
	v.maxHeightLength = length
	v.RequestLayout()
	return v
}

// SetMinimumWidthLength sets the smallest full width with a retained Length.
func (v *View) SetMinimumWidthLength(length Length) *View {
	if v == nil {
		return nil
	}
	v.minWidth = 0
	v.minWidthLength = length
	v.RequestLayout()
	return v
}

// SetMinimumHeightLength sets the smallest full height with a retained Length.
func (v *View) SetMinimumHeightLength(length Length) *View {
	if v == nil {
		return nil
	}
	v.minHeight = 0
	v.minHeightLength = length
	v.RequestLayout()
	return v
}

// SetAspectRatio constrains an unexplicit axis to width/height=ratio. A
// non-positive value clears the ratio. When both axes are explicitly sized,
// those explicit dimensions win.
func (v *View) SetAspectRatio(ratio float32) *View {
	if v == nil {
		return nil
	}
	if ratio <= 0 {
		v.aspectRatio = 0
	} else {
		v.aspectRatio = ratio
	}
	v.RequestLayout()
	return v
}

// AspectRatio returns the requested width/height ratio, or zero when unset.
func (v *View) AspectRatio() float32 {
	if v == nil {
		return 0
	}
	return v.aspectRatio
}

func (v *View) windowDimensions() (width, height float32) {
	if v == nil || v.root == nil {
		return 0, 0
	}
	return v.root.width, v.root.height
}

func resolveViewLength(
	length Length,
	fallback float32,
	available float32,
	v *View,
) (float32, bool) {
	if length.isSet() {
		windowWidth, windowHeight := v.windowDimensions()
		if windowWidth <= 0 {
			windowWidth = available
		}
		if windowHeight <= 0 {
			windowHeight = available
		}
		return length.Resolve(available, windowWidth, windowHeight)
	}
	if fallback > 0 {
		return fallback, true
	}
	return 0, false
}

func layoutWidthSpec(v *View, available, margin float32) MeasureSpec {
	containing := max(available-margin, 0)
	if v != nil && v.lp.WidthLength.isSet() {
		width, _ := resolveViewLength(v.lp.WidthLength, 0, containing, v)
		return MakeMeasureSpec(width, MeasureExactly).withAvailable(containing)
	}
	var want float32
	if v != nil {
		want = v.lp.Width
	}
	return axisSpec(available, want, margin).withAvailable(containing)
}

func layoutHeightSpec(v *View, available, margin float32) MeasureSpec {
	containing := max(available-margin, 0)
	if v != nil && v.lp.HeightLength.isSet() {
		height, _ := resolveViewLength(v.lp.HeightLength, 0, containing, v)
		return MakeMeasureSpec(height, MeasureExactly).withAvailable(containing)
	}
	var want float32
	if v != nil {
		want = v.lp.Height
	}
	return axisSpec(available, want, margin).withAvailable(containing)
}

func intrinsicWidthSpec(v *View, available, margin float32) MeasureSpec {
	if v != nil && !v.lp.WidthLength.isSet() && v.lp.Width == MatchParent {
		containing := max(available-margin, 0)
		return axisSpec(available, WrapContent, margin).withAvailable(containing)
	}
	return layoutWidthSpec(v, available, margin)
}

type dimensionBounds struct {
	min      float32
	max      float32
	maxIsSet bool
	exact    bool
	value    float32
}

func (v *View) boundsForAxis(
	spec MeasureSpec,
	horizontal bool,
	windowWidth, windowHeight float32,
) dimensionBounds {
	available := spec.Available
	if available <= 0 {
		available = spec.Size
	}
	var (
		minLength, maxLength Length
		minDIP, maxDIP       float32
	)
	if horizontal {
		minLength, minDIP = v.minWidthLength, v.minWidth
		maxLength, maxDIP = v.maxWidthLength, v.maxWidth
	} else {
		minLength, minDIP = v.minHeightLength, v.minHeight
		maxLength, maxDIP = v.maxHeightLength, v.maxHeight
	}
	minValue, minSet := resolveViewLength(minLength, minDIP, available, v)
	if !minSet {
		minValue = 0
	}
	maxValue, maxSet := resolveViewLength(maxLength, maxDIP, available, v)
	if maxSet && maxValue < minValue {
		maxValue = minValue
	}
	if spec.Mode == MeasureAtMost {
		if !maxSet || spec.Size < maxValue {
			maxValue = spec.Size
			maxSet = true
		}
	}
	return dimensionBounds{
		min:      minValue,
		max:      maxValue,
		maxIsSet: maxSet,
		exact:    spec.Mode == MeasureExactly,
		value:    spec.Size,
	}
}

func clampBounds(value float32, bounds dimensionBounds) float32 {
	if value < bounds.min && (bounds.maxIsSet == false || bounds.min <= bounds.max) {
		value = bounds.min
	}
	if bounds.maxIsSet && value > bounds.max {
		value = bounds.max
	}
	return max(value, 0)
}

func (v *View) constrainMeasurement(
	width, height float32,
	widthSpec, heightSpec MeasureSpec,
) (float32, float32) {
	windowWidth, windowHeight := v.windowDimensions()
	widthBounds := v.boundsForAxis(widthSpec, true, windowWidth, windowHeight)
	heightBounds := v.boundsForAxis(heightSpec, false, windowWidth, windowHeight)

	if widthBounds.exact {
		width = widthBounds.value
	}
	if heightBounds.exact {
		height = heightBounds.value
	}
	width = clampBounds(width, widthBounds)
	height = clampBounds(height, heightBounds)

	if v.aspectRatio <= 0 {
		return width, height
	}
	switch {
	case widthBounds.exact && heightBounds.exact:
		return width, height
	case widthBounds.exact:
		return width, clampBounds(width/v.aspectRatio, heightBounds)
	case heightBounds.exact:
		return clampBounds(height*v.aspectRatio, widthBounds), height
	default:
		if width <= 0 && height > 0 {
			width = clampBounds(height*v.aspectRatio, widthBounds)
		}
		height = clampBounds(width/v.aspectRatio, heightBounds)
		nextWidth := clampBounds(height*v.aspectRatio, widthBounds)
		if nextWidth != width {
			width = nextWidth
			height = clampBounds(width/v.aspectRatio, heightBounds)
		}
		return width, height
	}
}
