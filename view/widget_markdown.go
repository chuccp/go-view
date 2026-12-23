package view

import (
	"strings"
)

// MarkdownView renders a practical CommonMark-style subset as a scrollable
// retained view: headings, paragraphs, lists, blockquotes, fenced code,
// horizontal rules, emphasis, inline code and links.
type MarkdownView struct {
	*View

	source       string
	blocks       []markdownBlock
	onLink       func(text, url string)
	scrollY      float32
	lines        []markdownLine
	linkBoxes    []markdownLinkBox
	layoutWidth  float32
	layoutHeight float32
	layoutDirty  bool
	runeWidths   map[markdownRuneWidthKey]float32
	layoutCache  map[float32]markdownLayoutCacheEntry
	layoutOrder  []float32
	layoutBytes  int
	layoutBuilds int
	asciiPaint   Paint
	asciiGen     uint32
	asciiSeen    [128]uint32
	asciiWidths  [128]float32
	layoutMin    float32
	layoutMax    float32
	viewportTop  float32
	viewportH    float32
	widthScratch []float32

	selectable      bool
	selectionStart  int
	selectionEnd    int
	selectionAnchor int
	selecting       bool
	selectionText   string
	selectionLines  []markdownSelectionLine
	selectionCanvas Canvas
}

type markdownBlockKind uint8

const (
	markdownParagraph markdownBlockKind = iota
	markdownHeading
	markdownList
	markdownQuote
	markdownCode
	markdownRule
)

type markdownBlock struct {
	kind        markdownBlockKind
	level       int
	ordered     bool
	number      int
	text        string
	code        []string
	inline      []markdownRune
	inlineReady bool
}

type markdownRuneWidthKey struct {
	r     rune
	paint Paint
}

type markdownTextStyle struct {
	format RichTextStyle
	scale  float32
	mono   bool
	link   string
}

type markdownRune struct {
	r     rune
	style markdownTextStyle
}

type markdownLineRun struct {
	text  string
	bytes []byte
	style markdownTextStyle
	x     float32
	width float32
}

type markdownLine struct {
	top    float32
	height float32
	runs   []markdownLineRun
	quote  bool
	code   bool
	rule   bool
}

type markdownLinkBox struct {
	rect Rect
	text string
	url  string
}

type markdownLayoutCacheEntry struct {
	lines     []markdownLine
	linkBoxes []markdownLinkBox
	height    float32
	minWidth  float32
	maxWidth  float32
	bytes     int
}

const (
	maxMarkdownLayoutCacheEntries = 320
	maxMarkdownLayoutCacheBytes   = 16 << 20
)

// NewMarkdownView creates an empty Markdown document view.
func NewMarkdownView(ctx Context) *MarkdownView {
	m := &MarkdownView{}
	m.View = NewCustomView(ctx, m)
	m.View.tag = "Markdown"
	m.SetFocusable(true)
	m.SetClickable(true)
	m.selectable = true
	m.SetAccessibilityRole(AccessibilityStaticText)
	m.layoutDirty = true
	return m
}

// SetMarkdown parses and replaces the document.
func (m *MarkdownView) SetMarkdown(source string) *MarkdownView {
	if m == nil {
		return nil
	}
	source = strings.ReplaceAll(source, "\r\n", "\n")
	source = strings.ReplaceAll(source, "\r", "\n")
	m.source = source
	m.blocks = parseMarkdown(source)
	m.layoutCache = nil
	m.layoutOrder = nil
	m.layoutBytes = 0
	m.layoutDirty = true
	m.scrollY = 0
	if scroll := enclosingScrollView(m.View); scroll != nil {
		scroll.ScrollToTop()
	}
	m.resetSelection()
	m.SetContentDescription(source)
	m.RequestLayout()
	m.Invalidate()
	return m
}

// Markdown returns the original Markdown source.
func (m *MarkdownView) Markdown() string {
	if m == nil {
		return ""
	}
	return m.source
}

// OnLinkClick installs a callback for activated Markdown links.
func (m *MarkdownView) OnLinkClick(fn func(text, url string)) *MarkdownView {
	if m != nil {
		m.onLink = fn
	}
	return m
}

// ScrollTo scrolls vertically to an offset in DIPs.
func (m *MarkdownView) ScrollTo(offset float32) *MarkdownView {
	if m == nil {
		return nil
	}
	if scroll := enclosingScrollView(m.View); scroll != nil {
		scroll.ScrollTo(offset)
		return m
	}
	maxScroll := max(0, m.layoutHeight-m.GetHeight())
	m.scrollY = clampFloat(offset, 0, maxScroll)
	m.Invalidate()
	return m
}

// ScrollOffset returns the vertical scroll offset.
func (m *MarkdownView) ScrollOffset() float32 {
	if m == nil {
		return 0
	}
	if scroll := enclosingScrollView(m.View); scroll != nil {
		return scroll.ScrollY()
	}
	return m.scrollY
}

// MeasureContent implements Measurer.
func (m *MarkdownView) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if m == nil {
		return Size{}
	}
	layoutWidth := max(width.Size, 1)
	desiredWidth := layoutWidth
	if width.Mode == MeasureUnspecified {
		desiredWidth = m.desiredMarkdownWidth(v, c)
		layoutWidth = max(desiredWidth, 1)
	}
	if c != nil {
		m.layout(v, c, layoutWidth)
	}
	return Size{Width: desiredWidth, Height: m.layoutHeight}
}

// DrawContent implements Drawer.
func (m *MarkdownView) DrawContent(v *View, c Canvas, bounds Rect) {
	if m == nil || v == nil || c == nil {
		return
	}
	width := max(bounds.Width(), 1)
	if m.layoutDirty || !nearf(m.layoutWidth, width) {
		m.layout(v, c, width)
	}
	m.selectionCanvas = c
	m.selectionText, m.selectionLines = m.buildSelectionModel()
	maxScroll := max(0, m.layoutHeight-bounds.Height())
	if enclosingScrollView(v) == nil {
		m.scrollY = clampFloat(m.scrollY, 0, maxScroll)
	}
	viewportTop := m.viewportTop
	viewportHeight := m.viewportH
	if viewportHeight <= 0 {
		viewportTop = m.scrollY
		viewportHeight = bounds.Height()
	}
	for lineIndex, line := range m.lines {
		top := line.top - m.scrollY
		if line.top+line.height < viewportTop || line.top > viewportTop+viewportHeight {
			continue
		}
		if line.rule {
			y := top + line.height/2
			c.DrawRect(Rect{Left: bounds.Left, Top: y, Right: bounds.Right, Bottom: y + 1}, Paint{Color: v.Theme().Border})
			continue
		}
		if line.quote {
			c.DrawRect(
				Rect{Left: bounds.Left, Top: top, Right: bounds.Left + 3, Bottom: top + line.height},
				Paint{Color: v.Theme().Accent.Alpha(0.7 * v.effectiveAlpha())},
			)
		}
		if line.code {
			c.DrawRect(
				Rect{Left: bounds.Left, Top: top, Right: bounds.Right, Bottom: top + line.height},
				Paint{Color: v.Theme().Surface.Alpha(v.effectiveAlpha())},
			)
		}
		if lineIndex < len(m.selectionLines) {
			m.drawLineSelection(
				v,
				c,
				bounds,
				line,
				m.selectionLines[lineIndex],
				top,
			)
		}
		for _, run := range line.runs {
			if run.style.format.Background.A != 0 {
				c.DrawRect(
					Rect{Left: bounds.Left + run.x, Top: top + 1, Right: bounds.Left + run.x + run.width, Bottom: top + line.height - 1},
					Paint{Color: run.style.format.Background.Alpha(v.effectiveAlpha())},
				)
			}
			p := markdownPaint(v, run.style)
			if run.style.link != "" {
				p.Color = v.Theme().Accent.Alpha(v.effectiveAlpha())
			}
			baseline := top + line.height*0.78
			c.DrawText(run.text, bounds.Left+run.x, baseline, p)
			if run.style.link != "" || run.style.format.Underline {
				c.DrawRect(
					Rect{Left: bounds.Left + run.x, Top: baseline + 2, Right: bounds.Left + run.x + run.width, Bottom: baseline + 3},
					Paint{Color: p.Color},
				)
			}
			if run.style.format.Strikethrough {
				y := baseline - p.TextSize*0.3
				c.DrawRect(
					Rect{Left: bounds.Left + run.x, Top: y, Right: bounds.Left + run.x + run.width, Bottom: y + 1},
					Paint{Color: p.Color},
				)
			}
		}
	}
}

func (m *MarkdownView) setScrollViewport(top, height float32) {
	if m == nil {
		return
	}
	m.viewportTop = max(top, 0)
	m.viewportH = max(height, 0)
}

// OnDetachedFromWindow clears the clipping hint supplied by an outer scroller.
func (m *MarkdownView) OnDetachedFromWindow(*View) {
	if m != nil {
		m.viewportTop = 0
		m.viewportH = 0
	}
}

// OnWheel scrolls the document.
func (m *MarkdownView) HandleWheel(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil || ev.DeltaY == 0 {
		return
	}
	if enclosingScrollView(v) != nil {
		return
	}
	m.ScrollTo(m.scrollY + ev.DeltaY*max(v.resolvedFontSize()*2.2, 32))
	ev.PreventDefault()
}

// OnKeyDown implements keyboard scrolling.
func (m *MarkdownView) HandleKeyDown(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil {
		return
	}
	if m.HandleMarkdownKeyDown(ev) {
		return
	}
	viewport := v.GetHeight()
	if m.viewportH > 0 {
		viewport = m.viewportH
	}
	page := max(viewport*0.85, 32)
	switch ev.Key {
	case KeyUp:
		m.ScrollTo(m.scrollY - 32)
	case KeyDown:
		m.ScrollTo(m.scrollY + 32)
	case KeyPageUp:
		m.ScrollTo(m.scrollY - page)
	case KeyPageDown:
		m.ScrollTo(m.scrollY + page)
	case KeyHome:
		m.ScrollTo(0)
	case KeyEnd:
		m.ScrollTo(m.layoutHeight)
	default:
		return
	}
	ev.PreventDefault()
}

// OnMouseDown activates a link under the pointer and otherwise focuses the
// document for keyboard scrolling.
func (m *MarkdownView) HandleMouseDown(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	local := Rect{
		Left:   ev.OffsetX,
		Top:    ev.OffsetY + m.scrollY,
		Right:  ev.OffsetX,
		Bottom: ev.OffsetY + m.scrollY,
	}
	for _, link := range m.linkBoxes {
		if local.Left >= link.rect.Left && local.Left <= link.rect.Right &&
			local.Top >= link.rect.Top && local.Top <= link.rect.Bottom {
			if m.onLink != nil {
				m.onLink(link.text, link.url)
			}
			ev.PreventDefault()
			return
		}
	}
	m.HandleMarkdownMouseDown(v, ev)
}

// HandleMouseMove extends rendered-text selection.
func (m *MarkdownView) HandleMouseMove(v *View, ev *Event) {
	m.HandleMarkdownMouseMove(v, ev)
}

// HandleMouseUp ends rendered-text selection.
func (m *MarkdownView) HandleMouseUp(_ *View, _ *Event) {
	m.HandleMarkdownMouseUp()
}

// HandleDblClick selects rendered text below the pointer.
func (m *MarkdownView) HandleDblClick(v *View, ev *Event) {
	m.HandleMarkdownDblClick(v, ev)
}

// CursorAt uses the I-beam over selectable rendered text.
func (m *MarkdownView) CursorAt(v *View, _, _ float32) CursorShape {
	if m == nil || v == nil || !m.selectable || v.isDisabled() {
		return CursorDefault
	}
	return CursorText
}

// SaveViewState stores the scroll offset.
func (m *MarkdownView) SaveViewState(_ *View, state StateWriter) {
	if m != nil && state != nil && enclosingScrollView(m.View) == nil {
		state.PutFloat("scrollY", m.scrollY)
	}
}

// RestoreViewState restores the scroll offset.
func (m *MarkdownView) RestoreViewState(_ *View, state StateReader) {
	if m == nil || state == nil {
		return
	}
	if offset, ok := state.GetFloat("scrollY"); ok {
		m.ScrollTo(offset)
	}
}

func markdownPaint(v *View, style markdownTextStyle) Paint {
	size := v.resolvedFontSize() * style.scale
	if size <= 0 {
		size = v.resolvedFontSize()
	}
	color := v.resolvedTextColor()
	if style.format.Color.A != 0 {
		color = style.format.Color
	}
	return Paint{
		Color:     color.Alpha(v.effectiveAlpha()),
		TextSize:  size,
		Bold:      v.resolvedBold() || style.format.Bold,
		Italic:    style.format.Italic,
		Monospace: style.mono,
		Align:     Start,
	}
}

func nearf(a, b float32) bool {
	return absf(a-b) < 0.001
}
