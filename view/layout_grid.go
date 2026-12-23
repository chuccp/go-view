package view

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// GridLayout arranges children in rows and columns. Tracks can be fixed,
// auto-sized, fractional, or a fixed minimum that also receives a fraction.
type GridLayout struct {
	*ViewGroup

	columns       []GridTrack
	rows          []GridTrack
	layoutColumns []GridTrack
	layoutRows    []GridTrack
	rowGap        float32
	columnGap     float32
	layoutColGap  float32
	gravity       Gravity
	dense         bool
	areas         map[string]GridArea
	configError   error
	layoutError   error
	columnFitRuns []gridFitRun
	rowFitRuns    []gridFitRun
	templateRev   uint64
	templateCache map[gridTemplateCacheKey]gridTemplateResolution
	templateBuild uint64

	sharedColumnStart   int
	sharedColumnSpan    int
	sharedColumnSizes   []float32
	sharedColumnReady   bool
	columnsMeasureReady bool

	placed       []gridPlacement
	columnSizes  []float32
	rowSizes     []float32
	columnStarts []float32
	rowStarts    []float32
}

type gridPlacement struct {
	view                *View
	row, column         int
	rowSpan, columnSpan int
	explicitRow         bool
	explicitColumn      bool
}

type gridFitRun struct {
	start int
	count int
}

type gridTemplateAxis uint8

const (
	gridColumnAxis gridTemplateAxis = iota
	gridRowAxis
)

type gridTemplateCacheKey struct {
	revision  uint64
	axis      gridTemplateAxis
	mode      MeasureMode
	available uint32
	gap       uint32
}

type gridTemplateResolution struct {
	tracks []GridTrack
	runs   []gridFitRun
	err    error
}

// NewGridLayout creates an empty grid with one auto column.
func NewGridLayout(ctx Context) *GridLayout {
	g := &GridLayout{
		dense:         true,
		areas:         make(map[string]GridArea),
		templateRev:   1,
		templateCache: make(map[gridTemplateCacheKey]gridTemplateResolution),
	}
	g.ViewGroup = NewCustomViewGroup(ctx, g)
	return g
}

// SetDense enables compact back-filling of gaps. Dense placement is the
// compatibility default; pass false for sparse document-order placement.
func (g *GridLayout) SetDense(enabled bool) *GridLayout {
	if g == nil {
		return g
	}
	if g.dense != enabled {
		g.dense = enabled
		g.RequestLayout()
	}
	return g
}

// Dense reports whether automatic placement back-fills earlier gaps.
func (g *GridLayout) Dense() bool {
	return g != nil && g.dense
}

// SetSharedParentColumns aligns this nested GridLayout's columns with a range
// of columns in its direct parent GridLayout. start is 1-based and span is the
// number of parent tracks. Passing zero for both clears the binding.
func (g *GridLayout) SetSharedParentColumns(start, span int) *GridLayout {
	if g == nil {
		return nil
	}
	if start == 0 && span == 0 {
		g.sharedColumnStart = 0
		g.sharedColumnSpan = 0
		g.configError = nil
		g.invalidateGridTemplates()
		g.RequestLayout()
		return g
	}
	if start < 1 || span < 1 {
		g.sharedColumnStart = start
		g.sharedColumnSpan = span
		g.configError = fmt.Errorf(
			"view: shared parent columns need a positive 1-based start and span",
		)
		g.invalidateGridTemplates()
		g.RequestLayout()
		return g
	}
	g.sharedColumnStart = start
	g.sharedColumnSpan = span
	g.configError = nil
	g.invalidateGridTemplates()
	g.RequestLayout()
	return g
}

// SetGridArea declares a named 1-based rectangle used by View.SetGridArea.
func (g *GridLayout) SetGridArea(name string, area GridArea) *GridLayout {
	if g == nil {
		return nil
	}
	name = strings.TrimSpace(name)
	area.RowSpan = gridSpan(area.RowSpan)
	area.ColumnSpan = gridSpan(area.ColumnSpan)
	if name == "" || area.Row < 1 || area.Column < 1 {
		g.configError = fmt.Errorf("view: grid area %q requires a name and positive row/column", name)
		return g
	}
	if g.areas == nil {
		g.areas = make(map[string]GridArea)
	}
	g.areas[name] = area
	g.configError = nil
	g.RequestLayout()
	return g
}

// ClearGridAreas removes all named rectangles.
func (g *GridLayout) ClearGridAreas() *GridLayout {
	if g == nil {
		return nil
	}
	clear(g.areas)
	g.configError = nil
	g.RequestLayout()
	return g
}

// LastLayoutError reports the latest named-area or track configuration error
// encountered while preparing this grid.
func (g *GridLayout) LastLayoutError() error {
	if g == nil {
		return nil
	}
	return g.layoutError
}

// SetColumns replaces the column tracks.
func (g *GridLayout) SetColumns(tracks ...GridTrack) *GridLayout {
	if g == nil {
		return g
	}
	g.columns = g.columns[:0]
	for _, track := range tracks {
		cloned, err := cloneGridTrack(track)
		if err != nil {
			g.configError = err
			continue
		}
		g.columns = append(g.columns, cloned)
	}
	if len(g.columns) == len(tracks) {
		g.configError = nil
	}
	g.invalidateGridTemplates()
	g.RequestLayout()
	return g
}

// SetRows replaces the row tracks.
func (g *GridLayout) SetRows(tracks ...GridTrack) *GridLayout {
	if g == nil {
		return g
	}
	g.rows = g.rows[:0]
	for _, track := range tracks {
		cloned, err := cloneGridTrack(track)
		if err != nil {
			g.configError = err
			continue
		}
		g.rows = append(g.rows, cloned)
	}
	if len(g.rows) == len(tracks) {
		g.configError = nil
	}
	g.invalidateGridTemplates()
	g.RequestLayout()
	return g
}

func cloneGridTrack(track GridTrack) (GridTrack, error) {
	if track.Repeat == nil {
		return track, nil
	}
	cloned := track
	repeat := *track.Repeat
	if repeat.Track.Repeat != nil {
		return GridTrack{}, fmt.Errorf("view: nested grid repeat tracks are not supported")
	}
	if repeat.Mode == GridRepeatCount && repeat.Count <= 0 {
		return GridTrack{}, fmt.Errorf("view: grid repeat count must be positive")
	}
	repeat.Track = cloneNonRepeatingGridTrack(repeat.Track)
	cloned.Repeat = &repeat
	return cloned, nil
}

func cloneNonRepeatingGridTrack(track GridTrack) GridTrack {
	track.Repeat = nil
	return track
}

func (g *GridLayout) invalidateGridTemplates() {
	if g == nil {
		return
	}
	g.templateRev++
	if g.templateRev == 0 {
		g.templateRev = 1
	}
	clear(g.templateCache)
}

func (g *GridLayout) parentSharedColumns(
	view *View,
) (sizes []float32, gap float32, ready bool, err error) {
	if g == nil || view == nil {
		return nil, 0, false, fmt.Errorf(
			"view: shared parent columns require an attached GridLayout",
		)
	}
	parentView := view.parentView()
	var parent *GridLayout
	if parentView != nil {
		parent, _ = parentView.content.(*GridLayout)
	}
	if parent == nil {
		return nil, 0, false, fmt.Errorf(
			"view: shared parent columns require a direct parent GridLayout",
		)
	}
	start := g.sharedColumnStart - 1
	end := start + g.sharedColumnSpan
	if start < 0 || g.sharedColumnSpan < 1 ||
		end > len(parent.layoutColumns) {
		return nil, parent.columnGap, false, fmt.Errorf(
			"view: shared parent columns %d..%d exceed %d parent columns",
			g.sharedColumnStart, end, len(parent.layoutColumns),
		)
	}
	if !parent.columnsMeasureReady {
		return nil, parent.columnGap, false, nil
	}
	if end > len(parent.columnSizes) {
		return nil, parent.columnGap, false, fmt.Errorf(
			"view: parent grid column sizes are unavailable",
		)
	}
	return append([]float32(nil), parent.columnSizes[start:end]...),
		parent.columnGap, true, nil
}

// SetGap sets both row and column gaps in DIPs.
func (g *GridLayout) SetGap(dp float32) *GridLayout {
	if g == nil {
		return g
	}
	g.rowGap, g.columnGap = max(0, dp), max(0, dp)
	g.RequestLayout()
	return g
}

// Gap is a chain alias for SetGap.
func (g *GridLayout) Gap(dp float32) *GridLayout { return g.SetGap(dp) }

// SetRowGap sets the gap between rows in DIPs.
func (g *GridLayout) SetRowGap(dp float32) *GridLayout {
	if g == nil {
		return g
	}
	g.rowGap = max(0, dp)
	g.RequestLayout()
	return g
}

// SetColumnGap sets the gap between columns in DIPs.
func (g *GridLayout) SetColumnGap(dp float32) *GridLayout {
	if g == nil {
		return g
	}
	g.columnGap = max(0, dp)
	g.RequestLayout()
	return g
}

// SetGravity sets default alignment for children inside their grid cells.
func (g *GridLayout) SetGravity(gravity Gravity) *GridLayout {
	if g == nil {
		return g
	}
	g.gravity = gravity
	g.RequestLayout()
	return g
}

func (g *GridLayout) prepare(
	v *View,
	width MeasureSpec,
	availableWidth float32,
	height MeasureSpec,
	availableHeight float32,
) {
	g.placed = g.placed[:0]
	g.layoutError = g.configError
	g.layoutColGap = g.columnGap
	g.sharedColumnSizes = g.sharedColumnSizes[:0]
	g.sharedColumnReady = false
	g.columnsMeasureReady = false
	var fixedColumns []GridTrack
	var fixedColumnRuns []gridFitRun
	var err error
	if g.sharedColumnStart != 0 || g.sharedColumnSpan != 0 {
		sizes, gap, ready, sharedErr := g.parentSharedColumns(v)
		g.layoutColGap = gap
		if sharedErr != nil {
			g.layoutError = sharedErr
		}
		count := max(g.sharedColumnSpan, 1)
		if ready && sharedErr == nil {
			g.sharedColumnReady = true
			g.sharedColumnSizes = append(g.sharedColumnSizes, sizes...)
			fixedColumns = make([]GridTrack, len(sizes))
			for index, size := range sizes {
				fixedColumns[index] = GridFixedTrack(size)
			}
		} else {
			fixedColumns = make([]GridTrack, count)
		}
	} else {
		fixedColumns, fixedColumnRuns, err = g.resolveGridTemplate(
			gridColumnAxis,
			g.columns,
			width.Mode,
			availableWidth,
			g.columnGap,
		)
		if err != nil {
			g.layoutError = err
			fixedColumns = nil
			fixedColumnRuns = nil
		}
	}
	fixedRows, fixedRowRuns, err := g.resolveGridTemplate(
		gridRowAxis,
		g.rows,
		height.Mode,
		availableHeight,
		g.rowGap,
	)
	if err != nil {
		g.layoutError = err
		fixedRows = nil
		fixedRowRuns = nil
	}
	columnCount := len(fixedColumns)
	for _, child := range v.orderedArrangementChildren() {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		item := GridItem{}
		if child.lp.Grid != nil {
			item = *child.lp.Grid
		}
		if item.Area != "" {
			if area, exists := g.areas[item.Area]; exists {
				item.Column = area.Column
				item.ColumnSpan = area.ColumnSpan
			} else {
				continue
			}
		}
		if item.Column > 0 {
			columnCount = max(columnCount, item.Column+gridSpan(item.ColumnSpan)-1)
		} else {
			columnCount = max(columnCount, gridSpan(item.ColumnSpan))
		}
	}
	columnCount = max(1, columnCount)

	occupied := make(map[[2]int]bool)
	placements := make([]gridPlacement, 0, len(v.children))
	for _, child := range v.orderedArrangementChildren() {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		item := GridItem{}
		if child.lp.Grid != nil {
			item = *child.lp.Grid
		}
		explicitRow, explicitColumn := item.Row > 0, item.Column > 0
		if item.Area != "" {
			area, exists := g.areas[item.Area]
			if !exists {
				if g.layoutError == nil {
					g.layoutError = fmt.Errorf(
						"view: grid area %q is not declared",
						item.Area,
					)
				}
			} else {
				item.Row, item.Column = area.Row, area.Column
				item.RowSpan, item.ColumnSpan = area.RowSpan, area.ColumnSpan
				explicitRow, explicitColumn = true, true
			}
		}
		placement := gridPlacement{
			view:           child,
			row:            max(0, item.Row-1),
			column:         max(0, item.Column-1),
			rowSpan:        gridSpan(item.RowSpan),
			columnSpan:     gridSpan(item.ColumnSpan),
			explicitRow:    explicitRow,
			explicitColumn: explicitColumn,
		}
		if placement.column >= columnCount {
			placement.column = columnCount - 1
		}
		placement.columnSpan = min(placement.columnSpan, columnCount-placement.column)
		placements = append(placements, placement)
	}

	// Explicit rectangles claim their cells first. Explicit overlaps remain
	// allowed; automatic placement avoids all claimed cells.
	for i := range placements {
		placement := &placements[i]
		if !placement.explicitRow || !placement.explicitColumn {
			continue
		}
		g.clampPlacement(placement, columnCount)
		gridOccupy(occupied, *placement)
	}
	cursorRow, cursorColumn := 0, 0
	for i := range placements {
		placement := &placements[i]
		if placement.explicitRow && placement.explicitColumn {
			continue
		}
		if g.dense || placement.explicitRow || placement.explicitColumn {
			g.placeAutomatic(placement, occupied, columnCount, len(placements))
		} else {
			g.placeSparse(
				placement,
				occupied,
				columnCount,
				len(placements),
				cursorRow,
				cursorColumn,
			)
			cursorColumn = placement.column + placement.columnSpan
			if cursorColumn >= columnCount {
				cursorRow = placement.row + 1
				cursorColumn = 0
			} else {
				cursorRow = placement.row
			}
		}
		gridOccupy(occupied, *placement)
	}
	if len(fixedColumnRuns) > 0 {
		before := len(fixedColumns)
		fixedColumns = collapseAutoFitTracks(
			placements,
			fixedColumns,
			fixedColumnRuns,
			false,
		)
		columnCount -= before - len(fixedColumns)
	}
	if len(fixedRowRuns) > 0 {
		fixedRows = collapseAutoFitTracks(
			placements,
			fixedRows,
			fixedRowRuns,
			true,
		)
	}

	rowCount := len(fixedRows)
	for _, placement := range placements {
		rowCount = max(rowCount, placement.row+placement.rowSpan)
	}
	rowCount = max(1, rowCount)
	g.layoutColumns = append(g.layoutColumns[:0], fixedColumns...)
	for len(g.layoutColumns) < columnCount {
		g.layoutColumns = append(g.layoutColumns, GridAutoTrack())
	}
	g.layoutRows = append(g.layoutRows[:0], fixedRows...)
	for len(g.layoutRows) < rowCount {
		g.layoutRows = append(g.layoutRows, GridAutoTrack())
	}
	g.placed = placements
}

func gridSpan(span int) int {
	if span < 1 {
		return 1
	}
	return span
}

func gridExplicitRow(placement gridPlacement) bool {
	return placement.explicitRow
}

func gridExplicitColumn(placement gridPlacement) bool {
	return placement.explicitColumn
}

func (g *GridLayout) resolveGridTemplate(
	axis gridTemplateAxis,
	templates []GridTrack,
	mode MeasureMode,
	available, gap float32,
) ([]GridTrack, []gridFitRun, error) {
	key := gridTemplateCacheKey{
		revision:  g.templateRev,
		axis:      axis,
		mode:      mode,
		available: math.Float32bits(available),
		gap:       math.Float32bits(gap),
	}
	if cached, ok := g.templateCache[key]; ok {
		return cloneGridTracks(cached.tracks),
			append([]gridFitRun(nil), cached.runs...),
			cached.err
	}
	tracks, runs, err := resolveGridTemplates(
		templates, mode, available, gap,
	)
	if g.templateCache == nil {
		g.templateCache = make(map[gridTemplateCacheKey]gridTemplateResolution)
	}
	g.templateCache[key] = gridTemplateResolution{
		tracks: cloneGridTracks(tracks),
		runs:   append([]gridFitRun(nil), runs...),
		err:    err,
	}
	g.templateBuild++
	return tracks, runs, err
}

func cloneGridTracks(tracks []GridTrack) []GridTrack {
	if len(tracks) == 0 {
		return nil
	}
	return append([]GridTrack(nil), tracks...)
}

func resolveGridTemplates(
	templates []GridTrack,
	mode MeasureMode,
	available, gap float32,
) ([]GridTrack, []gridFitRun, error) {
	if len(templates) == 0 {
		return nil, nil, nil
	}
	fixedSum, fixedCount := float32(0), 0
	for _, template := range templates {
		if template.Repeat == nil {
			fixedSum += gridTrackMinimum(template)
			fixedCount++
			continue
		}
		repeat := template.Repeat
		if repeat.Mode == GridRepeatCount {
			if repeat.Count <= 0 {
				return nil, nil, fmt.Errorf("view: grid repeat count must be positive")
			}
			minimum := gridTrackMinimum(repeat.Track)
			fixedSum += minimum * float32(repeat.Count)
			fixedCount += repeat.Count
		}
	}
	resolved := make([]GridTrack, 0, len(templates)*2)
	var fitRuns []gridFitRun
	usedMinimum := fixedSum
	usedCount := fixedCount
	for _, template := range templates {
		if template.Repeat == nil {
			resolved = append(resolved, template)
			continue
		}
		repeat := template.Repeat
		if repeat.Track.Repeat != nil {
			return nil, nil, fmt.Errorf("view: nested grid repeat tracks are not supported")
		}
		count := repeat.Count
		if repeat.Mode != GridRepeatCount {
			minimum := gridTrackMinimum(repeat.Track)
			if minimum <= 0 {
				return nil, nil, fmt.Errorf(
					"view: automatic grid repeat requires a positive track minimum",
				)
			}
			count = 1
			if mode != MeasureUnspecified && available > 0 {
				numerator := available - usedMinimum
				if usedCount > 0 {
					numerator -= gap * float32(usedCount-1)
				} else {
					numerator += gap
				}
				count = max(int(numerator/(minimum+gap)), 1)
			}
			usedMinimum += minimum * float32(count)
			usedCount += count
		}
		start := len(resolved)
		for copyIndex := 0; copyIndex < count; copyIndex++ {
			resolved = append(resolved, cloneNonRepeatingGridTrack(repeat.Track))
		}
		if repeat.Mode == GridRepeatAutoFit {
			fitRuns = append(fitRuns, gridFitRun{start: start, count: count})
		}
	}
	return resolved, fitRuns, nil
}

func gridTrackMinimum(track GridTrack) float32 {
	if track.MinSize > 0 {
		return max(track.MinSize, 0)
	}
	return max(track.Size, 0)
}

func collapseAutoFitTracks(
	placements []gridPlacement,
	tracks []GridTrack,
	runs []gridFitRun,
	rows bool,
) []GridTrack {
	used := make([]bool, len(tracks))
	for _, placement := range placements {
		start, span := placement.column, placement.columnSpan
		if rows {
			start, span = placement.row, placement.rowSpan
		}
		for index := start; index < start+span && index < len(used); index++ {
			used[index] = true
		}
	}
	remove := make(map[int]bool)
	for _, run := range runs {
		for index := run.start; index < run.start+run.count && index < len(used); index++ {
			if !used[index] {
				remove[index] = true
			}
		}
	}
	if len(remove) == 0 {
		return tracks
	}
	indexes := make([]int, 0, len(remove))
	for index := range remove {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	for placementIndex := range placements {
		coordinate := &placements[placementIndex].column
		if rows {
			coordinate = &placements[placementIndex].row
		}
		offset := 0
		for _, removed := range indexes {
			if *coordinate > removed {
				offset++
			}
		}
		*coordinate -= offset
	}
	for index := len(indexes) - 1; index >= 0; index-- {
		removed := indexes[index]
		tracks = append(tracks[:removed], tracks[removed+1:]...)
	}
	return tracks
}

func (g *GridLayout) clampPlacement(placement *gridPlacement, columnCount int) {
	if placement == nil {
		return
	}
	placement.row = max(0, placement.row)
	placement.column = clampInt(placement.column, 0, max(0, columnCount-1))
	placement.rowSpan = max(1, placement.rowSpan)
	placement.columnSpan = clampInt(placement.columnSpan, 1, max(1, columnCount-placement.column))
}

func (g *GridLayout) placeAutomatic(
	placement *gridPlacement,
	occupied map[[2]int]bool,
	columnCount, itemCount int,
) {
	if placement == nil {
		return
	}
	g.clampPlacement(placement, columnCount)
	explicitRow := gridExplicitRow(*placement)
	explicitColumn := gridExplicitColumn(*placement)
	maxRows := max(32, itemCount*2+placement.rowSpan+len(g.rows)+1)
	switch {
	case explicitRow:
		for column := 0; column <= columnCount-placement.columnSpan; column++ {
			placement.column = column
			if gridFree(occupied, *placement) {
				return
			}
		}
		placement.column = 0
		return
	case explicitColumn:
		for row := 0; row < maxRows; row++ {
			placement.row = row
			if gridFree(occupied, *placement) {
				return
			}
		}
		placement.row = maxRows
		return
	default:
		for row := 0; row < maxRows; row++ {
			placement.row = row
			for column := 0; column <= columnCount-placement.columnSpan; column++ {
				placement.column = column
				if gridFree(occupied, *placement) {
					return
				}
			}
		}
	}
	placement.row = maxRows
	placement.column = 0
}

func (g *GridLayout) placeSparse(
	placement *gridPlacement,
	occupied map[[2]int]bool,
	columnCount, itemCount, startRow, startColumn int,
) {
	if placement == nil {
		return
	}
	placement.columnSpan = min(
		max(placement.columnSpan, 1),
		max(columnCount, 1),
	)
	maxRows := max(32, itemCount*2+placement.rowSpan+len(g.rows)+1)
	startRow = max(startRow, 0)
	startColumn = max(startColumn, 0)
	for row := startRow; row < maxRows; row++ {
		firstColumn := 0
		if row == startRow {
			firstColumn = startColumn
		}
		for column := firstColumn; column <= columnCount-placement.columnSpan; column++ {
			placement.row, placement.column = row, column
			if gridFree(occupied, *placement) {
				return
			}
		}
	}
	placement.row, placement.column = maxRows, 0
}

func gridFree(occupied map[[2]int]bool, placement gridPlacement) bool {
	for row := placement.row; row < placement.row+placement.rowSpan; row++ {
		for column := placement.column; column < placement.column+placement.columnSpan; column++ {
			if occupied[[2]int{row, column}] {
				return false
			}
		}
	}
	return true
}

func gridOccupy(occupied map[[2]int]bool, placement gridPlacement) {
	for row := placement.row; row < placement.row+placement.rowSpan; row++ {
		for column := placement.column; column < placement.column+placement.columnSpan; column++ {
			occupied[[2]int{row, column}] = true
		}
	}
}

// MeasureContent implements Measurer.
func (g *GridLayout) MeasureContent(
	v *View,
	c Canvas,
	width, height MeasureSpec,
) Size {
	availableW := flexLimit(width)
	availableH := flexLimit(height)
	g.prepare(v, width, availableW, height, availableH)

	for _, placement := range g.placed {
		child := placement.view
		margins := child.lp.Margins
		child.measure(c,
			intrinsicWidthSpec(child, availableW, margins.Horizontal()),
			layoutHeightIntrinsicSpec(child, availableH, margins.Vertical()),
		)
	}

	g.columnSizes = g.resolveColumnTracks(width, availableW)
	g.columnsMeasureReady = true
	for _, placement := range g.placed {
		cellWidth := gridTrackExtent(
			g.columnSizes, placement.column, placement.columnSpan, g.layoutColGap,
		)
		child := placement.view
		margins := child.lp.Margins
		child.measure(c,
			layoutWidthSpec(child, cellWidth, margins.Horizontal()),
			layoutHeightIntrinsicSpec(child, availableH, margins.Vertical()),
		)
	}

	g.rowSizes = g.resolveRowTracks(height, availableH)
	for _, placement := range g.placed {
		cellWidth := gridTrackExtent(
			g.columnSizes, placement.column, placement.columnSpan, g.layoutColGap,
		)
		cellHeight := gridTrackExtent(g.rowSizes, placement.row, placement.rowSpan, g.rowGap)
		child := placement.view
		margins := child.lp.Margins
		child.measure(c,
			layoutWidthSpec(child, cellWidth, margins.Horizontal()),
			layoutHeightSpec(child, cellHeight, margins.Vertical()),
		)
	}
	g.columnStarts = gridTrackStarts(g.columnSizes, g.layoutColGap)
	g.rowStarts = gridTrackStarts(g.rowSizes, g.rowGap)
	return Size{
		Width:  gridTracksTotal(g.columnSizes, g.layoutColGap),
		Height: gridTracksTotal(g.rowSizes, g.rowGap),
	}
}

func layoutHeightIntrinsicSpec(v *View, available, margin float32) MeasureSpec {
	if v != nil && !v.lp.HeightLength.isSet() && v.lp.Height == MatchParent {
		containing := max(available-margin, 0)
		return axisSpec(available, WrapContent, margin).withAvailable(containing)
	}
	return layoutHeightSpec(v, available, margin)
}

func (g *GridLayout) resolveColumnTracks(spec MeasureSpec, available float32) []float32 {
	if g.sharedColumnReady {
		return append([]float32(nil), g.sharedColumnSizes...)
	}
	sizes := make([]float32, len(g.layoutColumns))
	for i, track := range g.layoutColumns {
		sizes[i] = gridClampTrack(track, track.Size)
	}
	for _, placement := range g.placed {
		if placement.columnSpan != 1 || !gridTrackFlexible(g.layoutColumns[placement.column]) {
			continue
		}
		required := placement.view.measuredW + placement.view.lp.Margins.Horizontal()
		sizes[placement.column] = gridClampTrack(
			g.layoutColumns[placement.column],
			max(sizes[placement.column], required),
		)
	}
	for _, placement := range g.placed {
		if placement.columnSpan <= 1 {
			continue
		}
		required := placement.view.measuredW + placement.view.lp.Margins.Horizontal()
		current := gridTrackExtent(sizes, placement.column, placement.columnSpan, g.layoutColGap)
		gridSpreadDeficit(g.layoutColumns, sizes, placement.column, placement.columnSpan, required-current)
	}
	g.distributeTrackSpace(spec, available, sizes, g.layoutColumns, g.layoutColGap)
	return sizes
}

func (g *GridLayout) resolveRowTracks(spec MeasureSpec, available float32) []float32 {
	sizes := make([]float32, len(g.layoutRows))
	for i, track := range g.layoutRows {
		sizes[i] = gridClampTrack(track, track.Size)
	}
	for _, placement := range g.placed {
		if placement.rowSpan != 1 || !gridTrackFlexible(g.layoutRows[placement.row]) {
			continue
		}
		required := placement.view.measuredH + placement.view.lp.Margins.Vertical()
		sizes[placement.row] = gridClampTrack(
			g.layoutRows[placement.row],
			max(sizes[placement.row], required),
		)
	}
	for _, placement := range g.placed {
		if placement.rowSpan <= 1 {
			continue
		}
		required := placement.view.measuredH + placement.view.lp.Margins.Vertical()
		current := gridTrackExtent(sizes, placement.row, placement.rowSpan, g.rowGap)
		gridSpreadDeficit(g.layoutRows, sizes, placement.row, placement.rowSpan, required-current)
	}
	g.distributeTrackSpace(spec, available, sizes, g.layoutRows, g.rowGap)
	return sizes
}

func gridTrackAuto(track GridTrack) bool {
	return track.Weight <= 0 &&
		(track.AutoMax ||
			track.Size <= 0 && track.MinSize <= 0 && track.MaxSize <= 0)
}

func gridTrackFlexible(track GridTrack) bool {
	return track.Weight > 0 || gridTrackAuto(track)
}

func gridClampTrack(track GridTrack, size float32) float32 {
	size = max(size, gridTrackMinimum(track))
	if track.MaxSize > 0 {
		size = min(size, max(track.MaxSize, gridTrackMinimum(track)))
	}
	return size
}

func gridSpreadDeficit(tracks []GridTrack, sizes []float32, start, span int, deficit float32) {
	if deficit <= 0 {
		return
	}
	var flexible []int
	for i := start; i < start+span && i < len(tracks); i++ {
		if gridTrackFlexible(tracks[i]) {
			flexible = append(flexible, i)
		}
	}
	if len(flexible) == 0 {
		return
	}
	gridDistributeEqual(sizes, tracks, flexible, deficit)
}

func (g *GridLayout) distributeTrackSpace(
	spec MeasureSpec,
	available float32,
	sizes []float32,
	tracks []GridTrack,
	gap float32,
) {
	if len(sizes) == 0 || spec.Mode == MeasureUnspecified {
		return
	}
	gapTotal := gap * float32(max(0, len(sizes)-1))
	remaining := available - gapTotal - gridTracksTotal(sizes, 0)
	if remaining <= 0 {
		return
	}
	var weighted []int
	var auto []int
	for i, track := range tracks {
		if track.Weight > 0 {
			weighted = append(weighted, i)
		} else if gridTrackAuto(track) {
			auto = append(auto, i)
		}
	}
	if len(weighted) > 0 {
		gridDistributeWeighted(sizes, tracks, weighted, remaining)
		return
	}
	if spec.Mode == MeasureExactly && len(auto) > 0 {
		gridDistributeEqual(sizes, tracks, auto, remaining)
	}
}

func gridDistributeEqual(
	sizes []float32,
	tracks []GridTrack,
	indexes []int,
	amount float32,
) {
	active := append([]int(nil), indexes...)
	for amount > 0.001 && len(active) > 0 {
		share := amount / float32(len(active))
		next := active[:0]
		progressed := float32(0)
		for _, index := range active {
			capacity := gridTrackCapacity(tracks[index], sizes[index])
			if capacity <= 0 {
				continue
			}
			added := min(share, capacity)
			sizes[index] += added
			amount -= added
			progressed += added
			if capacity-added > 0.001 {
				next = append(next, index)
			}
		}
		if progressed <= 0.001 {
			break
		}
		active = next
	}
}

func gridDistributeWeighted(
	sizes []float32,
	tracks []GridTrack,
	indexes []int,
	amount float32,
) {
	active := append([]int(nil), indexes...)
	for amount > 0.001 && len(active) > 0 {
		weightTotal := float32(0)
		for _, index := range active {
			weightTotal += max(tracks[index].Weight, 0)
		}
		if weightTotal <= 0 {
			return
		}
		roundAmount := amount
		next := active[:0]
		progressed := float32(0)
		for _, index := range active {
			capacity := gridTrackCapacity(tracks[index], sizes[index])
			if capacity <= 0 {
				continue
			}
			share := roundAmount * max(tracks[index].Weight, 0) / weightTotal
			added := min(share, capacity)
			sizes[index] += added
			amount -= added
			progressed += added
			if capacity-added > 0.001 {
				next = append(next, index)
			}
		}
		if progressed <= 0.001 {
			break
		}
		active = next
	}
}

func gridTrackCapacity(track GridTrack, size float32) float32 {
	if track.MaxSize <= 0 {
		return float32(1 << 20)
	}
	return max(track.MaxSize-size, 0)
}

func gridTrackExtent(sizes []float32, start, span int, gap float32) float32 {
	var total float32
	for i := start; i < start+span && i < len(sizes); i++ {
		if i > start {
			total += gap
		}
		total += sizes[i]
	}
	return total
}

func gridTracksTotal(sizes []float32, gap float32) float32 {
	var total float32
	for i, size := range sizes {
		if i > 0 {
			total += gap
		}
		total += size
	}
	return total
}

func gridTrackStarts(sizes []float32, gap float32) []float32 {
	starts := make([]float32, len(sizes))
	var cursor float32
	for i, size := range sizes {
		starts[i] = cursor
		cursor += size + gap
	}
	return starts
}

// LayoutContent implements Layouter.
func (g *GridLayout) LayoutContent(v *View, bounds Rect) {
	for _, placement := range g.placed {
		child := placement.view
		if child == nil || placement.row >= len(g.rowStarts) || placement.column >= len(g.columnStarts) {
			continue
		}
		left := g.columnStarts[placement.column]
		top := g.rowStarts[placement.row]
		width := gridTrackExtent(
			g.columnSizes, placement.column, placement.columnSpan, g.layoutColGap,
		)
		height := gridTrackExtent(g.rowSizes, placement.row, placement.rowSpan, g.rowGap)
		margins := child.lp.Margins
		gravity := child.lp.Gravity
		if gravity == 0 {
			gravity = g.gravity
		}
		x := left + crossOffset(gravity, width, child.measuredW, margins.Left, margins.Right)
		y := top + crossOffsetVertical(gravity, height, child.measuredH, margins.Top, margins.Bottom)
		child.layout(Rect{
			Left: x, Top: y,
			Right: x + child.measuredW, Bottom: y + child.measuredH,
		})
	}
}
