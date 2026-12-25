package view

// FlexLayout lays children out on one or more flex lines.
type FlexLayout struct {
	*ViewGroup

	direction    FlexDirection
	wrap         FlexWrapMode
	justify      JustifyContent
	alignItems   Align
	alignContent AlignContent
	rowGap       float32
	columnGap    float32
	lines        []flexLine
}

type flexLine struct {
	items []*flexItemLayout
	main  float32
	cross float32
}

type flexItemLayout struct {
	view        *View
	baseMain    float32
	mainMargin  float32
	crossMargin float32
	grow        float32
	shrink      float32
	alignSelf   AlignSelf
}

// NewFlexLayout creates a row-oriented flex container.
func NewFlexLayout(ctx Context) *FlexLayout {
	f := &FlexLayout{}
	f.ViewGroup = NewCustomViewGroup(ctx, f)
	return f
}

// SetDirection changes the main and cross axes.
func (f *FlexLayout) SetDirection(direction FlexDirection) *FlexLayout {
	if f == nil {
		return f
	}
	f.direction = direction
	f.RequestLayout()
	return f
}

// SetWrap controls single-line and multi-line layout.
func (f *FlexLayout) SetWrap(wrap FlexWrapMode) *FlexLayout {
	if f == nil {
		return f
	}
	f.wrap = wrap
	f.RequestLayout()
	return f
}

// SetJustifyContent distributes items along each line's main axis.
func (f *FlexLayout) SetJustifyContent(justify JustifyContent) *FlexLayout {
	if f == nil {
		return f
	}
	f.justify = justify
	f.RequestLayout()
	return f
}

// SetAlignItems sets the default cross-axis alignment for items.
func (f *FlexLayout) SetAlignItems(align Align) *FlexLayout {
	if f == nil {
		return f
	}
	f.alignItems = align
	f.RequestLayout()
	return f
}

// SetAlignContent distributes wrapped lines on the cross axis.
func (f *FlexLayout) SetAlignContent(align AlignContent) *FlexLayout {
	if f == nil {
		return f
	}
	f.alignContent = align
	f.RequestLayout()
	return f
}

// SetGap sets both row and column gaps in DIPs.
func (f *FlexLayout) SetGap(dp float32) *FlexLayout {
	if f == nil {
		return f
	}
	f.rowGap, f.columnGap = max(0, dp), max(0, dp)
	f.RequestLayout()
	return f
}

// Gap is a chain alias for SetGap.
func (f *FlexLayout) Gap(dp float32) *FlexLayout { return f.SetGap(dp) }

// SetRowGap sets the gap between wrapped lines in DIPs.
func (f *FlexLayout) SetRowGap(dp float32) *FlexLayout {
	if f == nil {
		return f
	}
	f.rowGap = max(0, dp)
	f.RequestLayout()
	return f
}

// SetColumnGap sets the gap between items in DIPs.
func (f *FlexLayout) SetColumnGap(dp float32) *FlexLayout {
	if f == nil {
		return f
	}
	f.columnGap = max(0, dp)
	f.RequestLayout()
	return f
}

func (f *FlexLayout) isRow() bool {
	return f.direction == FlexRow || f.direction == FlexRowReverse
}

func (f *FlexLayout) reversed() bool {
	return f.direction == FlexRowReverse || f.direction == FlexColumnReverse
}

func (f *FlexLayout) mainGap() float32 {
	if f.isRow() {
		return f.columnGap
	}
	return f.rowGap
}

func (f *FlexLayout) crossGap() float32 {
	if f.isRow() {
		return f.rowGap
	}
	return f.columnGap
}

func flexItemFor(v *View) FlexItem {
	if v != nil && v.lp.Flex != nil {
		item := *v.lp.Flex
		if item.Grow < 0 {
			item.Grow = 0
		}
		if item.Shrink < 0 {
			item.Shrink = 0
		}
		return item
	}
	return FlexItem{Grow: 0, Shrink: 1, Basis: FlexBasisAuto}
}

func flexLimit(spec MeasureSpec) float32 {
	if spec.Mode == MeasureUnspecified {
		return 1e7
	}
	return max(0, spec.Size)
}

func flexMainSize(v *View, row bool) float32 {
	if row {
		return v.measuredW
	}
	return v.measuredH
}

func flexCrossSize(v *View, row bool) float32 {
	if row {
		return v.measuredH
	}
	return v.measuredW
}

func flexMainMargin(v *View, row bool) float32 {
	if row {
		return v.lp.Margins.Horizontal()
	}
	return v.lp.Margins.Vertical()
}

func flexCrossMargin(v *View, row bool) float32 {
	if row {
		return v.lp.Margins.Vertical()
	}
	return v.lp.Margins.Horizontal()
}

func (f *FlexLayout) measureFlexItem(
	child *View,
	c Canvas,
	mainLimit, crossLimit float32,
	item FlexItem,
) {
	row := f.isRow()
	mainMargin := flexMainMargin(child, row)
	widthSpec := layoutWidthSpec(child, mainLimit, child.lp.Margins.Horizontal())
	heightSpec := layoutHeightSpec(child, crossLimit, child.lp.Margins.Vertical())
	var mainSpec, crossSpec MeasureSpec
	if row {
		mainSpec, crossSpec = widthSpec, heightSpec
	} else {
		mainSpec, crossSpec = heightSpec, widthSpec
	}
	if item.BasisLength.isSet() {
		basis, _ := resolveViewLength(
			item.BasisLength,
			0,
			max(mainLimit-mainMargin, 0),
			child,
		)
		mainSpec = MakeMeasureSpec(basis, MeasureExactly).withAvailable(mainSpec.Available)
	} else {
		switch {
		case item.Basis == MatchParent:
			want := max(0, mainLimit-mainMargin)
			mainSpec = MakeMeasureSpec(want, MeasureExactly).withAvailable(mainSpec.Available)
		case item.Basis >= 0:
			mainSpec = MakeMeasureSpec(item.Basis, MeasureExactly).withAvailable(mainSpec.Available)
		}
	}
	widthSpec, heightSpec = measureSizeForAxis(row, mainSpec, crossSpec)
	child.measure(c, widthSpec, heightSpec)
}

func measureSizeForAxis(row bool, main, cross MeasureSpec) (MeasureSpec, MeasureSpec) {
	if row {
		return main, cross
	}
	return cross, main
}

func (f *FlexLayout) remeasureMain(
	child *View,
	c Canvas,
	main, crossLimit float32,
) {
	main = max(0, main)
	row := f.isRow()
	margin := flexCrossMargin(child, row)
	if row {
		available := child.lastWidthSpec.Available
		child.measure(
			c,
			MakeMeasureSpec(main, MeasureExactly).withAvailable(available),
			layoutHeightSpec(child, crossLimit, margin),
		)
		return
	}
	available := child.lastHeightSpec.Available
	child.measure(
		c,
		layoutWidthSpec(child, crossLimit, margin),
		MakeMeasureSpec(main, MeasureExactly).withAvailable(available),
	)
}

func (f *FlexLayout) remeasureCross(child *View, c Canvas, cross float32) {
	cross = max(0, cross)
	row := f.isRow()
	main := flexMainSize(child, row)
	if row {
		child.measure(
			c,
			MakeMeasureSpec(main, MeasureExactly).withAvailable(child.lastWidthSpec.Available),
			MakeMeasureSpec(cross, MeasureExactly).withAvailable(child.lastHeightSpec.Available),
		)
		return
	}
	child.measure(
		c,
		MakeMeasureSpec(cross, MeasureExactly).withAvailable(child.lastWidthSpec.Available),
		MakeMeasureSpec(main, MeasureExactly).withAvailable(child.lastHeightSpec.Available),
	)
}

// MeasureContent implements Measurer.
func (f *FlexLayout) MeasureContent(
	v *View,
	c Canvas,
	width, height MeasureSpec,
) Size {
	f.lines = f.lines[:0]
	row := f.isRow()
	mainLimit := flexLimit(width)
	crossLimit := flexLimit(height)
	if !row {
		mainLimit = flexLimit(height)
		crossLimit = flexLimit(width)
	}
	mainCanWrap := f.wrap != FlexNoWrap && width.Mode != MeasureUnspecified
	if !row {
		mainCanWrap = f.wrap != FlexNoWrap && height.Mode != MeasureUnspecified
	}

	var current *flexLine
	var usedMain float32
	for _, child := range v.orderedArrangementChildren() {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		item := flexItemFor(child)
		f.measureFlexItem(child, c, mainLimit, crossLimit, item)
		outer := flexMainSize(child, row) + flexMainMargin(child, row)
		needsLine := current == nil
		if current != nil && mainCanWrap && len(current.items) > 0 {
			withGap := f.mainGap()
			if usedMain+withGap+outer > mainLimit {
				needsLine = true
			}
		}
		if needsLine {
			f.lines = append(f.lines, flexLine{})
			current = &f.lines[len(f.lines)-1]
			usedMain = 0
		}
		if len(current.items) > 0 {
			usedMain += f.mainGap()
		}
		entry := &flexItemLayout{
			view:        child,
			baseMain:    flexMainSize(child, row),
			mainMargin:  flexMainMargin(child, row),
			crossMargin: flexCrossMargin(child, row),
			grow:        item.Grow,
			shrink:      item.Shrink,
			alignSelf:   item.AlignSelf,
		}
		current.items = append(current.items, entry)
		usedMain += outer
	}

	for i := range f.lines {
		singleLineFillsCross := f.wrap == FlexNoWrap &&
			((row && height.Mode == MeasureExactly) || (!row && width.Mode == MeasureExactly))
		f.resolveLine(&f.lines[i], c, mainLimit, crossLimit, singleLineFillsCross)
	}
	f.stretchLines(f.lines, c, crossLimit)

	var contentMain, contentCross float32
	for i, line := range f.lines {
		contentMain = max(contentMain, line.main)
		if i > 0 {
			contentCross += f.crossGap()
		}
		contentCross += line.cross
	}
	if f.alignContent == AlignContentStretch && len(f.lines) > 0 &&
		((row && height.Mode != MeasureUnspecified) || (!row && width.Mode != MeasureUnspecified)) {
		contentCross = max(contentCross, crossLimit)
	}
	if row {
		return Size{Width: contentMain, Height: contentCross}
	}
	return Size{Width: contentCross, Height: contentMain}
}

func (f *FlexLayout) resolveLine(
	line *flexLine,
	c Canvas,
	mainLimit, crossLimit float32,
	fillCross bool,
) {
	if line == nil || len(line.items) == 0 {
		return
	}
	gapTotal := f.mainGap() * float32(len(line.items)-1)
	var base float32
	for _, item := range line.items {
		base += item.baseMain + item.mainMargin
	}
	free := mainLimit - gapTotal - base
	sizes := f.resolveFlexibleMainSizes(line.items, c, free, crossLimit)
	line.cross = 0
	for i, item := range line.items {
		f.remeasureMain(item.view, c, sizes[i], crossLimit)
		line.cross = max(line.cross, flexCrossSize(item.view, f.isRow())+item.crossMargin)
	}
	if fillCross && len(line.items) > 0 {
		line.cross = max(line.cross, crossLimit)
	}

	for _, item := range line.items {
		align := alignForSelf(item.alignSelf, f.alignItems)
		if align == Stretch {
			f.remeasureCross(item.view, c, line.cross-item.crossMargin)
		}
	}
	var used float32
	for i, item := range line.items {
		if i > 0 {
			used += f.mainGap()
		}
		used += sizes[i] + item.mainMargin
	}
	line.main = used
}

// resolveFlexibleMainSizes implements the CSS flexbox grow/shrink loop with
// min/max constraints. The previous one-pass formula could assign 150 DIP to a
// max-width:120 item (the View clamped back to 120) while still giving the
// other grow item only half of the remaining space, leaving a gap. Conversely,
// shrinking below min-width made the real children wider than their allocated
// boxes and overflow the line. Here an item that hits its View min/max size is
// frozen at the measured constrained size and the remaining free space is
// redistributed among the still-flexible siblings.
func (f *FlexLayout) resolveFlexibleMainSizes(
	items []*flexItemLayout,
	c Canvas,
	free, crossLimit float32,
) []float32 {
	const epsilon float32 = 0.05
	row := f.isRow()
	sizes := make([]float32, len(items))
	proposed := make([]float32, len(items))
	frozen := make([]bool, len(items))
	floorClamped := make([]bool, len(items))
	for i, item := range items {
		sizes[i] = item.baseMain
	}
	if len(items) == 0 || absFloat32(free) <= epsilon {
		return sizes
	}
	growing := free > 0
	// Every pass freezes at least one constrained item, so len(items)+1
	// iterations are sufficient; the extra pass handles rounding.
	for pass := 0; pass < len(items)+2; pass++ {
		var factorTotal float32
		for i, item := range items {
			if frozen[i] {
				continue
			}
			if growing {
				if item.grow > 0 {
					factorTotal += item.grow
				}
			} else if item.shrink > 0 {
				factorTotal += item.shrink * item.baseMain
			}
		}
		if factorTotal <= 0 {
			break
		}
		// Grow uses the original flex base sizes both for free-space math and
		// for factor weights. Shrink uses scaled flex-shrink factors.
		used := f.mainGap() * float32(len(items)-1)
		for i, item := range items {
			if frozen[i] {
				used += sizes[i] + item.mainMargin
			} else {
				used += item.baseMain + item.mainMargin
			}
		}
		// Recover the line's main-axis limit from the entry free space. After
		// an item freezes at its min/max, this remaining space is smaller (for
		// grow) or more negative (for shrink) and must be redistributed.
		mainLimit := free
		for _, item := range items {
			mainLimit += item.baseMain + item.mainMargin
		}
		mainLimit += f.mainGap() * float32(len(items)-1)
		remaining := mainLimit - used
		if absFloat32(remaining) <= epsilon {
			break
		}
		for i, item := range items {
			proposed[i] = item.baseMain
			floorClamped[i] = false
			if frozen[i] {
				proposed[i] = sizes[i]
				continue
			}
			if growing {
				if item.grow > 0 {
					proposed[i] = item.baseMain + remaining*item.grow/factorTotal
				}
			} else if item.shrink > 0 {
				raw := item.baseMain + remaining*(item.shrink*item.baseMain)/factorTotal
				if raw < 0 {
					// A zero-size floor is a CSS min-width constraint too.
					// Freeze this item at zero and redistribute its remaining
					// deficit instead of stopping with unused space.
					raw = 0
					floorClamped[i] = true
				}
				proposed[i] = raw
			}
		}
		clamped := false
		for i, item := range items {
			if frozen[i] {
				continue
			}
			// Non-participating items (grow/shrink disabled) keep their base
			// measurement; only remeasure participating candidates.
			if proposed[i] == item.baseMain {
				continue
			}
			f.remeasureMain(item.view, c, proposed[i], crossLimit)
			actual := flexMainSize(item.view, row)
			if floorClamped[i] || absFloat32(actual-proposed[i]) > epsilon {
				sizes[i] = actual
				frozen[i] = true
				clamped = true
			}
		}
		if !clamped {
			for i := range items {
				if frozen[i] {
					continue
				}
				if proposed[i] == items[i].baseMain {
					sizes[i] = items[i].baseMain
					continue
				}
				// The candidate was just remeasured and accepted without a
				// clamp; read the exact measured value below in final pass.
				sizes[i] = proposed[i]
			}
			break
		}
	}
	return sizes
}

func absFloat32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func (f *FlexLayout) stretchLines(lines []flexLine, c Canvas, crossLimit float32) {
	if f.alignContent != AlignContentStretch || len(lines) == 0 {
		return
	}
	var used float32
	for i := range lines {
		if i > 0 {
			used += f.crossGap()
		}
		used += lines[i].cross
	}
	extra := crossLimit - used
	if extra <= 0 {
		return
	}
	each := extra / float32(len(lines))
	for i := range lines {
		lines[i].cross += each
		for _, item := range lines[i].items {
			if alignForSelf(item.alignSelf, f.alignItems) == Stretch {
				f.remeasureCross(item.view, c, lines[i].cross-item.crossMargin)
			}
		}
	}
}

func alignForSelf(self AlignSelf, fallback Align) Align {
	switch self {
	case AlignSelfStart:
		return Start
	case AlignSelfCenter:
		return Center
	case AlignSelfEnd:
		return End
	case AlignSelfStretch:
		return Stretch
	default:
		return fallback
	}
}

// LayoutContent implements Layouter.
func (f *FlexLayout) LayoutContent(v *View, bounds Rect) {
	if len(f.lines) == 0 {
		return
	}
	row := f.isRow()
	mainSize, crossSize := bounds.Height(), bounds.Width()
	if row {
		mainSize, crossSize = bounds.Width(), bounds.Height()
	}
	lines := f.lines
	crossGap := f.crossGap()
	var linesCross float32
	for i, line := range lines {
		if i > 0 {
			linesCross += crossGap
		}
		linesCross += line.cross
	}
	extra := max(0, crossSize-linesCross)
	lineCross := make([]float32, len(lines))
	for i := range lines {
		lineCross[i] = lines[i].cross
	}
	var leading float32
	switch f.alignContent {
	case AlignContentCenter:
		leading = extra / 2
	case AlignContentEnd:
		leading = extra
	case AlignContentStretch:
		if len(lines) > 0 {
			for i := range lineCross {
				lineCross[i] += extra / float32(len(lines))
			}
		}
	}

	crossPositions := make([]float32, len(lines))
	if f.wrap == FlexWrapReverse {
		cursor := crossSize - leading
		for i := range lines {
			cursor -= lineCross[i]
			crossPositions[i] = cursor
			cursor -= crossGap
		}
	} else {
		cursor := leading
		for i := range lines {
			crossPositions[i] = cursor
			cursor += lineCross[i] + crossGap
		}
	}

	for lineIndex, line := range lines {
		if len(line.items) == 0 {
			continue
		}
		items := line.items
		if f.reversed() {
			items = append([]*flexItemLayout(nil), items...)
			for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
				items[left], items[right] = items[right], items[left]
			}
		}
		var used float32
		for i, item := range items {
			if i > 0 {
				used += f.mainGap()
			}
			used += flexMainSize(item.view, row) + item.mainMargin
		}
		start, extraGap := justifyPlacement(f.justify, mainSize, used, len(items))
		cursor := start
		for _, item := range items {
			child := item.view
			m := child.lp.Margins
			itemMain := flexMainSize(child, row)
			itemCross := flexCrossSize(child, row)
			align := alignForSelf(item.alignSelf, f.alignItems)
			if row {
				x := cursor + m.Left
				y := crossPositions[lineIndex] + alignOffset(align, lineCross[lineIndex], itemCross, m.Top, m.Bottom)
				child.layout(Rect{Left: x, Top: y, Right: x + itemMain, Bottom: y + itemCross})
			} else {
				y := cursor + m.Top
				x := crossPositions[lineIndex] + alignOffset(align, lineCross[lineIndex], itemCross, m.Left, m.Right)
				child.layout(Rect{Left: x, Top: y, Right: x + itemCross, Bottom: y + itemMain})
			}
			cursor += item.mainMargin + itemMain + f.mainGap() + extraGap
		}
	}
}

func justifyPlacement(mode JustifyContent, available, used float32, count int) (leading, extraGap float32) {
	if count <= 0 {
		return 0, 0
	}
	free := max(0, available-used)
	switch mode {
	case JustifyCenter:
		return free / 2, 0
	case JustifyEnd:
		return free, 0
	case JustifySpaceBetween:
		if count > 1 {
			return 0, free / float32(count-1)
		}
	case JustifySpaceAround:
		each := free / float32(count)
		return each / 2, each
	case JustifySpaceEvenly:
		each := free / float32(count+1)
		return each, each
	}
	return 0, 0
}

func alignOffset(align Align, available, size, startMargin, endMargin float32) float32 {
	switch align {
	case Center:
		return (available-size)/2 + (startMargin-endMargin)/2
	case End:
		return available - size - endMargin
	default:
		return startMargin
	}
}
