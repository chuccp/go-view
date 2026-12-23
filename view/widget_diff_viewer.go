package view

import (
	"fmt"
	"strconv"
	"strings"
)

// DiffLineKind identifies a unified diff line category.
type DiffLineKind uint8

const (
	DiffHeader DiffLineKind = iota
	DiffHunk
	DiffContext
	DiffAdded
	DiffRemoved
)

// DiffLine is one parsed unified diff row.
type DiffLine struct {
	Kind    DiffLineKind
	Text    string
	OldLine int
	NewLine int
}

// DiffViewer renders a scrollable unified diff with line numbers and semantic
// add/remove/hunk backgrounds.
type DiffViewer struct {
	*View

	diff                string
	lines               []DiffLine
	scrollX             float32
	scrollY             float32
	showLineNumbers     bool
	onLine              func(DiffLine)
	maxTextWidth        float32
	lineHeight          float32
	layoutDirty         bool
	verticalScrollbar   *Scrollbar
	horizontalScrollbar *Scrollbar
	scrollbarDragAxis   Axis
	scrollbarDragging   bool
	canvas              Canvas
}

// NewDiffViewer creates an empty unified diff viewer.
func NewDiffViewer(ctx Context) *DiffViewer {
	d := &DiffViewer{
		showLineNumbers: true,
		layoutDirty:     true,
		verticalScrollbar: NewScrollbar(ScrollbarOptions{
			Visible: true, Interactive: true, Width: 6,
		}),
		horizontalScrollbar: NewScrollbar(ScrollbarOptions{
			Visible: true, Interactive: true, Width: 6,
		}),
	}
	d.View = NewCustomView(ctx, d)
	d.SetFocusable(true)
	d.SetClickable(true)
	d.SetAccessibilityRole(AccessibilityGroup)
	return d
}

// SetDiff parses and replaces the unified diff.
func (d *DiffViewer) SetDiff(diff string) *DiffViewer {
	if d == nil {
		return nil
	}
	diff = strings.ReplaceAll(diff, "\r\n", "\n")
	diff = strings.ReplaceAll(diff, "\r", "\n")
	d.diff = diff
	d.lines = ParseUnifiedDiff(diff)
	d.scrollX = 0
	d.scrollY = 0
	d.layoutDirty = true
	d.RequestLayout()
	d.Invalidate()
	return d
}

// Diff returns the original unified diff text.
func (d *DiffViewer) Diff() string {
	if d == nil {
		return ""
	}
	return d.diff
}

// Lines returns a copy of the parsed diff rows.
func (d *DiffViewer) Lines() []DiffLine {
	if d == nil {
		return nil
	}
	return append([]DiffLine(nil), d.lines...)
}

// SetShowLineNumbers controls old/new source number gutters.
func (d *DiffViewer) SetShowLineNumbers(visible bool) *DiffViewer {
	if d != nil && d.showLineNumbers != visible {
		d.showLineNumbers = visible
		d.RequestLayout()
		d.Invalidate()
	}
	return d
}

// OnLineClick installs a callback for a clicked diff row.
func (d *DiffViewer) OnLineClick(fn func(DiffLine)) *DiffViewer {
	if d != nil {
		d.onLine = fn
	}
	return d
}

// SetScrollbar applies the same options to both diff scrollbars.
func (d *DiffViewer) SetScrollbar(options ScrollbarOptions) *DiffViewer {
	if d != nil {
		d.verticalScrollbar = NewScrollbar(options)
		d.horizontalScrollbar = NewScrollbar(options)
		d.Invalidate()
	}
	return d
}

// ScrollTo sets both scroll offsets.
func (d *DiffViewer) ScrollTo(x, y float32) *DiffViewer {
	if d == nil {
		return nil
	}
	d.scrollX = max(x, 0)
	d.scrollY = max(y, 0)
	d.Invalidate()
	return d
}

// MeasureContent implements Measurer.
func (d *DiffViewer) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if d == nil {
		return Size{}
	}
	p := d.diffPaint(v)
	lineHeight := v.resolvedFontSize() * 1.55
	desiredWidth := max(width.Size, 240)
	if c != nil {
		lineHeight = max(c.MeasureText("Ag", p).Height, v.resolvedFontSize()*1.45)
		d.maxTextWidth = 0
		for _, line := range d.lines {
			d.maxTextWidth = max(d.maxTextWidth, c.MeasureText(line.Text, p).Width)
		}
		desiredWidth = max(desiredWidth, d.maxTextWidth+d.gutterWidth(c, p)+24)
	}
	d.lineHeight = lineHeight
	d.layoutDirty = false
	return Size{
		Width:  desiredWidth,
		Height: float32(max(len(d.lines), 1)) * lineHeight,
	}
}

// DrawContent implements Drawer.
func (d *DiffViewer) DrawContent(v *View, c Canvas, bounds Rect) {
	if d == nil || v == nil || c == nil {
		return
	}
	p := d.diffPaint(v)
	if d.layoutDirty || d.lineHeight <= 0 {
		_ = d.MeasureContent(v, c, MakeMeasureSpec(bounds.Width(), MeasureAtMost), MakeMeasureSpec(bounds.Height(), MeasureAtMost))
	}
	d.canvas = c
	gutter := d.gutterWidth(c, p)
	contentWidth := max(bounds.Width()-gutter, 1)
	maxScrollX := max(0, d.maxTextWidth-contentWidth+12)
	d.scrollX = clampFloat(d.scrollX, 0, maxScrollX)
	maxScrollY := max(0, float32(len(d.lines))*d.lineHeight-bounds.Height())
	d.scrollY = clampFloat(d.scrollY, 0, maxScrollY)
	first := max(0, int(d.scrollY/d.lineHeight))
	last := min(len(d.lines), first+int(bounds.Height()/d.lineHeight)+2)
	for index := first; index < last; index++ {
		line := d.lines[index]
		top := bounds.Top + float32(index)*d.lineHeight - d.scrollY
		d.drawLineBackground(v, c, line, bounds, top)
		if d.showLineNumbers && line.Kind != DiffHeader {
			paint := p
			paint.Color = v.Theme().TextMuted.Alpha(v.effectiveAlpha())
			oldLabel, newLabel := "", ""
			if line.OldLine > 0 {
				oldLabel = strconv.Itoa(line.OldLine)
			}
			if line.NewLine > 0 {
				newLabel = strconv.Itoa(line.NewLine)
			}
			x := bounds.Left + 6
			c.DrawText(oldLabel, x, top+d.lineHeight*0.78, paint)
			x = bounds.Left + gutter*0.52
			c.DrawText(newLabel, x, top+d.lineHeight*0.78, paint)
		}
		textPaint := d.linePaint(v, p, line)
		c.DrawText(line.Text, bounds.Left+gutter-d.scrollX, top+d.lineHeight*0.78, textPaint)
	}
	if d.showLineNumbers {
		x := bounds.Left + d.gutterWidth(c, p)
		c.DrawRect(
			Rect{Left: x, Top: bounds.Top, Right: x + 1, Bottom: bounds.Bottom},
			Paint{Color: v.Theme().Border.Alpha(v.effectiveAlpha())},
		)
	}
}

func (d *DiffViewer) drawLineBackground(v *View, c Canvas, line DiffLine, bounds Rect, top float32) {
	var color Color
	switch line.Kind {
	case DiffAdded:
		color = RGBA(34, 197, 94, 0.14)
	case DiffRemoved:
		color = RGBA(239, 68, 68, 0.14)
	case DiffHunk:
		color = v.Theme().Accent.Alpha(0.10)
	case DiffHeader:
		color = v.Theme().Surface.Alpha(v.effectiveAlpha())
	default:
		return
	}
	c.DrawRect(
		Rect{Left: bounds.Left, Top: top, Right: bounds.Right, Bottom: top + d.lineHeight},
		Paint{Color: color.Alpha(v.effectiveAlpha())},
	)
}

func (d *DiffViewer) linePaint(v *View, base Paint, line DiffLine) Paint {
	switch line.Kind {
	case DiffAdded:
		base.Color = RGBA(22, 163, 74, 1)
		if v.Theme().Dark {
			base.Color = Hex("#86efac")
		}
	case DiffRemoved:
		base.Color = RGBA(220, 38, 38, 1)
		if v.Theme().Dark {
			base.Color = Hex("#fca5a5")
		}
	case DiffHunk, DiffHeader:
		base.Color = v.Theme().Accent
		base.Bold = true
	}
	base.Color = base.Color.Alpha(v.effectiveAlpha())
	return base
}

func (d *DiffViewer) diffPaint(v *View) Paint {
	return Paint{
		Color:     v.resolvedTextColor().Alpha(v.effectiveAlpha()),
		TextSize:  v.resolvedFontSize(),
		Monospace: true,
		Align:     Start,
	}
}

func (d *DiffViewer) gutterWidth(c Canvas, p Paint) float32 {
	if !d.showLineNumbers {
		return 0
	}
	digits := 2
	for _, line := range d.lines {
		digits = max(digits, len(strconv.Itoa(max(line.OldLine, line.NewLine))))
	}
	cell := c.MeasureText(strings.Repeat("0", digits)+" ", p).Width
	return cell*2 + 16
}

func (d *DiffViewer) scrollbarGeometry(bounds Rect, c Canvas, p Paint) (vertical, horizontal Rect, showVertical, showHorizontal bool) {
	if d == nil {
		return
	}
	gutter := d.gutterWidth(c, p)
	contentWidth := max(bounds.Width()-gutter, 1)
	bodyHeight := float32(len(d.lines)) * d.lineHeight
	showVertical = bodyHeight > bounds.Height()
	showHorizontal = d.maxTextWidth+12 > contentWidth
	width := float32(6)
	if d.verticalScrollbar != nil {
		width = d.verticalScrollbar.Options().Width
	}
	reserve := width + 4
	vertical = bounds
	if showHorizontal {
		vertical.Bottom -= reserve
	}
	horizontal = Rect{
		Left: bounds.Left + gutter, Top: bounds.Bottom - reserve,
		Right: bounds.Right, Bottom: bounds.Bottom,
	}
	if showVertical {
		horizontal.Right -= reserve
	}
	return
}

// DrawOverlay paints the shared vertical and horizontal scrollbars.
func (d *DiffViewer) DrawOverlay(v *View, c Canvas, bounds Rect) {
	if d == nil || v == nil || c == nil {
		return
	}
	p := d.diffPaint(v)
	vertical, horizontal, showVertical, showHorizontal := d.scrollbarGeometry(bounds, c, p)
	if showVertical && d.verticalScrollbar != nil {
		content := float32(len(d.lines)) * d.lineHeight
		d.verticalScrollbar.Draw(c, vertical, d.scrollY, content, vertical.Height(), AxisVertical)
	}
	if showHorizontal && d.horizontalScrollbar != nil {
		gutter := d.gutterWidth(c, p)
		viewport := max(bounds.Width()-gutter, 1)
		d.horizontalScrollbar.Draw(c, horizontal, d.scrollX, d.maxTextWidth+12, viewport, AxisHorizontal)
	}
}

// HitTestPointerOverlay reserves scrollbars before line click handling.
func (d *DiffViewer) HitTestPointerOverlay(v *View, x, y float32) bool {
	if d == nil || v == nil {
		return false
	}
	c := d.canvas
	if c == nil {
		return false
	}
	p := d.diffPaint(v)
	size := v.contentSize()
	vertical, horizontal, showVertical, showHorizontal := d.scrollbarGeometry(
		Rect{Right: size.Width, Bottom: size.Height}, c, p,
	)
	if showVertical && d.verticalScrollbar != nil {
		track := d.verticalScrollbar.trackRect(vertical, AxisVertical)
		if x >= track.Left-2 && x <= track.Right+2 && y >= track.Top && y <= track.Bottom {
			return true
		}
	}
	if showHorizontal && d.horizontalScrollbar != nil {
		track := d.horizontalScrollbar.trackRect(horizontal, AxisHorizontal)
		if x >= track.Left && x <= track.Right && y >= track.Top-2 && y <= track.Bottom+2 {
			return true
		}
	}
	return false
}

// OnWheel scrolls vertically, or horizontally when Shift is held.
func (d *DiffViewer) HandleWheel(_ *View, ev *Event) {
	if d == nil || ev == nil {
		return
	}
	if ev.ShiftKey || ev.DeltaX != 0 {
		delta := ev.DeltaX
		if delta == 0 {
			delta = ev.DeltaY
		}
		d.scrollX = max(d.scrollX+delta*48, 0)
	} else if ev.DeltaY != 0 {
		d.scrollY = max(d.scrollY+ev.DeltaY*d.lineHeight*3, 0)
	}
	d.Invalidate()
	ev.PreventDefault()
}

// OnKeyDown implements keyboard scrolling.
func (d *DiffViewer) HandleKeyDown(v *View, ev *Event) {
	if d == nil || v == nil || ev == nil {
		return
	}
	page := max(d.lineHeight*max(float32(int(v.GetHeight()/max(d.lineHeight, 1)))-1, 1), d.lineHeight)
	switch ev.Key {
	case KeyUp:
		d.scrollY = max(d.scrollY-d.lineHeight, 0)
	case KeyDown:
		d.scrollY += d.lineHeight
	case KeyPageUp:
		d.scrollY = max(d.scrollY-page, 0)
	case KeyPageDown:
		d.scrollY += page
	case KeyHome:
		d.scrollY = 0
	case KeyEnd:
		d.scrollY = max(0, float32(len(d.lines))*d.lineHeight-v.GetHeight())
	default:
		return
	}
	d.Invalidate()
	ev.PreventDefault()
}

// OnMouseDown reports the clicked row.
func (d *DiffViewer) HandleMouseDown(v *View, ev *Event) {
	if d == nil || v == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	if d.handleScrollbarPointer(v, ev, true) {
		return
	}
	v.RequestFocus()
	index := int((ev.OffsetY + d.scrollY) / max(d.lineHeight, 1))
	if index >= 0 && index < len(d.lines) && d.onLine != nil {
		d.onLine(d.lines[index])
	}
}

// HandleMouseMove continues dragging a diff scrollbar.
func (d *DiffViewer) HandleMouseMove(v *View, ev *Event) {
	if d != nil && d.scrollbarDragging {
		d.handleScrollbarPointer(v, ev, false)
	}
}

// HandleMouseUp ends diff scrollbar dragging.
func (d *DiffViewer) HandleMouseUp(v *View, ev *Event) {
	if d != nil && d.scrollbarDragging {
		d.handleScrollbarPointer(v, ev, false)
	}
}

func (d *DiffViewer) handleScrollbarPointer(v *View, ev *Event, down bool) bool {
	if d == nil || v == nil || ev == nil {
		return false
	}
	c := d.canvas
	if c == nil {
		return false
	}
	p := d.diffPaint(v)
	size := v.contentSize()
	bounds := Rect{Right: size.Width, Bottom: size.Height}
	vertical, horizontal, showVertical, showHorizontal := d.scrollbarGeometry(bounds, c, p)
	if down {
		d.scrollbarDragging = false
		if showVertical && d.verticalScrollbar != nil {
			track := d.verticalScrollbar.trackRect(vertical, AxisVertical)
			if ev.OffsetX >= track.Left-2 && ev.OffsetX <= track.Right+2 &&
				ev.OffsetY >= track.Top && ev.OffsetY <= track.Bottom {
				d.scrollbarDragAxis = AxisVertical
				d.scrollbarDragging = true
			}
		}
		if !d.scrollbarDragging && showHorizontal && d.horizontalScrollbar != nil {
			track := d.horizontalScrollbar.trackRect(horizontal, AxisHorizontal)
			if ev.OffsetX >= track.Left && ev.OffsetX <= track.Right &&
				ev.OffsetY >= track.Top-2 && ev.OffsetY <= track.Bottom+2 {
				d.scrollbarDragAxis = AxisHorizontal
				d.scrollbarDragging = true
			}
		}
		if !d.scrollbarDragging {
			return false
		}
	}
	if !d.scrollbarDragging {
		return false
	}

	bar := d.verticalScrollbar
	barBounds := vertical
	offset := d.scrollY
	viewport, content := vertical.Height(), float32(len(d.lines))*d.lineHeight
	if d.scrollbarDragAxis == AxisHorizontal {
		bar = d.horizontalScrollbar
		barBounds = horizontal
		offset = d.scrollX
		gutter := d.gutterWidth(c, p)
		viewport = max(bounds.Width()-gutter, 1)
		content = d.maxTextWidth + 12
	}
	next, handled := bar.HandlePointer(ev, barBounds, offset, viewport, content)
	if handled {
		if d.scrollbarDragAxis == AxisVertical {
			d.scrollY = max(next, 0)
		} else {
			d.scrollX = max(next, 0)
		}
		d.Invalidate()
		ev.PreventDefault()
		ev.StopPropagation()
	}
	if ev.Type == EventMouseUp {
		bar.CancelDrag()
		d.scrollbarDragging = false
	}
	return handled
}

// SaveViewState stores both scroll offsets.
func (d *DiffViewer) SaveViewState(_ *View, state StateWriter) {
	if d != nil && state != nil {
		state.PutFloat("scrollX", d.scrollX)
		state.PutFloat("scrollY", d.scrollY)
	}
}

// RestoreViewState restores both scroll offsets.
func (d *DiffViewer) RestoreViewState(_ *View, state StateReader) {
	if d == nil || state == nil {
		return
	}
	if x, ok := state.GetFloat("scrollX"); ok {
		d.scrollX = max(x, 0)
	}
	if y, ok := state.GetFloat("scrollY"); ok {
		d.scrollY = max(y, 0)
	}
	d.Invalidate()
}

// ParseUnifiedDiff parses the common unified diff format. It accepts multiple
// file sections and does not require a trailing newline.
func ParseUnifiedDiff(diff string) []DiffLine {
	diff = strings.ReplaceAll(diff, "\r\n", "\n")
	diff = strings.ReplaceAll(diff, "\r", "\n")
	source := strings.Split(diff, "\n")
	if len(source) > 0 && source[len(source)-1] == "" {
		source = source[:len(source)-1]
	}
	lines := make([]DiffLine, 0, len(source))
	oldLine, newLine := 0, 0
	inHunk := false
	for _, text := range source {
		if strings.HasPrefix(text, "@@") {
			var err error
			oldLine, newLine, err = parseDiffHunkRange(text)
			inHunk = err == nil
			lines = append(lines, DiffLine{Kind: DiffHunk, Text: text})
			continue
		}
		if strings.HasPrefix(text, "diff ") || strings.HasPrefix(text, "index ") ||
			(strings.HasPrefix(text, "--- ") && !inHunk) ||
			(strings.HasPrefix(text, "+++ ") && !inHunk) {
			lines = append(lines, DiffLine{Kind: DiffHeader, Text: text})
			continue
		}
		if strings.HasPrefix(text, "\\ No newline at end of file") {
			lines = append(lines, DiffLine{Kind: DiffHunk, Text: text})
			continue
		}
		if !inHunk || text == "" {
			lines = append(lines, DiffLine{Kind: DiffHeader, Text: text})
			continue
		}
		switch text[0] {
		case '+':
			lines = append(lines, DiffLine{Kind: DiffAdded, Text: text, NewLine: newLine})
			newLine++
		case '-':
			lines = append(lines, DiffLine{Kind: DiffRemoved, Text: text, OldLine: oldLine})
			oldLine++
		default:
			lines = append(lines, DiffLine{Kind: DiffContext, Text: text, OldLine: oldLine, NewLine: newLine})
			oldLine++
			newLine++
		}
	}
	return lines
}

func parseDiffHunkRange(header string) (oldLine, newLine int, err error) {
	oldAt := strings.Index(header, "-")
	newAt := strings.Index(header, "+")
	if oldAt < 0 || newAt < 0 || newAt <= oldAt {
		return 0, 0, fmt.Errorf("invalid hunk header")
	}
	oldStart := header[oldAt+1:]
	oldEnd := strings.IndexAny(oldStart, ", ")
	if oldEnd < 0 {
		return 0, 0, fmt.Errorf("invalid old range")
	}
	newStart := header[newAt+1:]
	newEnd := strings.IndexAny(newStart, ", ")
	if newEnd < 0 {
		return 0, 0, fmt.Errorf("invalid new range")
	}
	oldLine, err = strconv.Atoi(oldStart[:oldEnd])
	if err != nil {
		return 0, 0, err
	}
	newLine, err = strconv.Atoi(newStart[:newEnd])
	if err != nil {
		return 0, 0, err
	}
	return oldLine, newLine, nil
}
