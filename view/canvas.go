package view

import (
	"strings"
	"sync"
	"unicode"
)

// Canvas draws in DIPs. The origin is the top-left of the current view's
// content area; the Window translates and clips as it descends.
type Canvas interface {
	Save()
	Restore()
	Translate(dx, dy float32)
	Transform(matrix Matrix)
	Alpha(alpha float32)
	ClipRect(r Rect)
	ClipRoundRect(r Rect, radius float32)

	DrawRect(r Rect, p Paint)
	DrawRoundRect(r Rect, radius float32, p Paint)
	// DrawText draws one line with its baseline at y. x is the left edge for
	// AlignStart, the horizontal center for AlignCenter, and the right edge
	// for AlignEnd.
	DrawText(s string, x, y float32, p Paint)
	// MeasureText returns the line width and line height in DIPs.
	MeasureText(s string, p Paint) Size
	// DrawImage scales img into r. Paint's alpha channel controls opacity;
	// an alpha of 0 on an otherwise zero Paint means fully opaque. The color
	// channels are ignored.
	DrawImage(img *Image, r Rect, p Paint)
}

// PartialCanvas reports that pixels outside the current clip survive a paint
// pass. Window backends with retained backing surfaces can implement it to
// repaint only dirty regions.
type PartialCanvas interface {
	Canvas
	SupportsPartialPaint() bool
}

// DirtyRectCanvas receives the dirty region selected for the next paint pass.
// partial is false when the whole canvas must be repainted.
type DirtyRectCanvas interface {
	Canvas
	SetDirtyRect(rect Rect, partial bool)
}

// DirtyRegionCanvas receives all non-overlapping damage rectangles selected
// for the next paint pass. Renderers may use the regions for per-primitive
// clipping or hardware scissoring.
type DirtyRegionCanvas interface {
	Canvas
	SetDirtyRegions(rects []Rect, partial bool)
}

// DirtyIntentCanvas receives whether the paint was explicitly requested by a
// View/Window invalidation, as opposed to an OS repaint.
type DirtyIntentCanvas interface {
	Canvas
	SetDirtyIntent(explicit bool)
}

// ClipBoundsCanvas reports the current logical clip in window DIPs. The view
// tree uses it to skip complete off-screen subtrees before calling DrawContent.
type ClipBoundsCanvas interface {
	Canvas
	ClipBounds() Rect
}

// AxisClipCanvas intersects the current clip independently on one axis.
// Renderers without this extension clip both axes as a conservative fallback.
type AxisClipCanvas interface {
	ClipRectAxis(r Rect, horizontal bool)
}

// ClipPathCanvas intersects the current clip with an arbitrary resolution-
// independent path. Without this extension, callers conservatively clip to
// the path bounds.
type ClipPathCanvas interface {
	Canvas
	ClipPath(path *Path)
}

// ClipPath applies path as a clip. path is copied before being retained.
func ClipPath(canvas Canvas, path *Path) {
	if canvas == nil || path == nil || path.IsEmpty() {
		return
	}
	if native, ok := canvas.(ClipPathCanvas); ok {
		native.ClipPath(path.Clone())
		return
	}
	if bounds, ok := path.Bounds(); ok {
		canvas.ClipRect(bounds)
	}
}

// LineCap is the shape at the ends of a stroked path.
type LineCap uint8

const (
	LineCapButt LineCap = iota
	LineCapRound
	LineCapSquare
)

// LineJoin is the shape where two stroked segments meet.
type LineJoin uint8

const (
	LineJoinMiter LineJoin = iota
	LineJoinRound
	LineJoinBevel
)

// GradientStop is one color stop in a linear gradient. Offset is 0..1.
type GradientStop struct {
	Offset float32
	Color  Color
}

// LinearGradient is a color ramp from From to To in DIPs. Stops are sorted by
// offset with their colors interpolated in straight alpha.
type LinearGradient struct {
	From  Point
	To    Point
	Stops []GradientStop
}

// Paint describes a fill, stroke or text draw. Gradient, when non-nil, is used
// by FillPath and StrokePath instead of Color.
type Paint struct {
	Color       Color
	Gradient    *LinearGradient
	StrokeWidth float32 // 0 fills; >0 strokes
	LineCap     LineCap
	LineJoin    LineJoin
	TextSize    float32 // DIPs
	Bold        bool
	FontWeight  int // 100..900; Bold remains a compatibility shortcut
	// FontFamily preserves the legacy single-family field. FontFamilies holds
	// the retained ordered list created while applying configuration.
	FontFamily    string
	FontFamilies  *FontFamilySet
	Italic        bool
	Monospace     bool
	LetterSpacing float32 // extra DIPs between shaped text clusters
	Align         Align   // horizontal anchor interpreted by DrawText
}

// FontFamilySet is an immutable ordered primary/fallback family list.
type FontFamilySet struct {
	names []string
}

var fontFamilySets sync.Map

// NewFontFamilySet creates a retained font fallback list.
func NewFontFamilySet(names ...string) *FontFamilySet {
	cleaned := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		duplicate := false
		for _, existing := range cleaned {
			if existing == name {
				duplicate = true
				break
			}
		}
		if !duplicate {
			cleaned = append(cleaned, name)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	key := strings.Join(cleaned, "\x00")
	if existing, ok := fontFamilySets.Load(key); ok {
		return existing.(*FontFamilySet)
	}
	set := &FontFamilySet{names: cleaned}
	actual, _ := fontFamilySets.LoadOrStore(key, set)
	return actual.(*FontFamilySet)
}

// Len returns the retained family count.
func (s *FontFamilySet) Len() int {
	if s == nil {
		return 0
	}
	return len(s.names)
}

// At returns the retained family at index.
func (s *FontFamilySet) At(index int) string {
	if s == nil || index < 0 || index >= len(s.names) {
		return ""
	}
	return s.names[index]
}

// FontFamilyCount returns the number of retained families a draw will try.
func (p Paint) FontFamilyCount() int {
	if p.FontFamilies != nil && len(p.FontFamilies.names) > 0 {
		return len(p.FontFamilies.names)
	}
	if p.FontFamily != "" {
		return 1
	}
	return 0
}

// FontFamilyAt returns family at index, or the legacy single FontFamily.
func (p Paint) FontFamilyAt(index int) string {
	if p.FontFamilies != nil && index >= 0 && index < len(p.FontFamilies.names) {
		return p.FontFamilies.names[index]
	}
	if p.FontFamilies == nil && index == 0 {
		return p.FontFamily
	}
	return ""
}

// AlignedTextX converts a DrawText alignment anchor into the left edge of a
// run with the supplied measured width.
func AlignedTextX(anchor, measuredWidth float32, align Align) float32 {
	switch align {
	case Center:
		return anchor - measuredWidth/2
	case End:
		return anchor - measuredWidth
	default:
		return anchor
	}
}

// TextClusters splits text at grapheme-like boundaries suitable for applying
// inter-cluster spacing. Base runes, combining marks and joined sequences stay
// in one cluster.
func TextClusters(text string) []string {
	var clusters []string
	joinNext := false
	for _, r := range text {
		if len(clusters) > 0 && (joinNext ||
			unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) ||
			unicode.Is(unicode.Mc, r) || r == '\u200d') {
			clusters[len(clusters)-1] += string(r)
			joinNext = r == '\u200d'
			continue
		}
		clusters = append(clusters, string(r))
		joinNext = r == '\u200d'
	}
	return clusters
}

// PathCanvas is an optional acceleration interface for Canvas implementations
// that draw paths natively. FillPath and StrokePath prefer it.
type PathCanvas interface {
	Canvas
	FillPath(path *Path, paint Paint)
	StrokePath(path *Path, paint Paint)
}

// GradientCanvas is an optional acceleration interface for Canvas
// implementations that draw linear gradients natively.
type GradientCanvas interface {
	Canvas
	DrawLinearGradient(rect Rect, gradient *LinearGradient, alpha float32)
}

// TextLayoutCanvas forces complete shaping and font fallback for text. The
// regular DrawText implementation may use platform-specific fast paths; views
// that display arbitrary user data can use this interface when the fast path
// is not reliable for that data.
type TextLayoutCanvas interface {
	Canvas
	DrawTextLayout(text string, x, y float32, paint Paint)
}

// TextMeasurement is the vertical and horizontal geometry of one shaped run.
// Ascent and descent are measured from the common baseline in DIPs.
type TextMeasurement struct {
	Width           float32
	Height          float32
	Ascent, Descent float32
}

// TextMeasurementCanvas reports shaped vertical metrics in addition to the
// width and total height required by Canvas.MeasureText. Renderers without
// this extension use an 80/20 split of MeasureText.Height.
type TextMeasurementCanvas interface {
	Canvas
	MeasureTextMetrics(text string, paint Paint) TextMeasurement
}

// TextFontRun identifies the concrete font family selected for a displayed
// run. Resolved is false when the renderer can only report the requested
// family and cannot inspect its own fallback result.
type TextFontRun struct {
	Text     string
	Family   string
	Resolved bool
}

// TextFontDiagnosticsCanvas is implemented by renderers that can report the
// font family selected for each displayed run. Runs are returned in visual
// left-to-right order.
type TextFontDiagnosticsCanvas interface {
	Canvas
	InspectTextFontRuns(text string, paint Paint) []TextFontRun
}

// MeasureTextMetrics returns shaped metrics when the canvas supports them and
// a deterministic geometry fallback otherwise.
func MeasureTextMetrics(canvas Canvas, text string, paint Paint) TextMeasurement {
	if canvas == nil {
		size := paint.TextSize
		if size <= 0 {
			size = 12
		}
		return TextMeasurement{
			Height:  size * 1.4,
			Ascent:  size * 1.12,
			Descent: size * 0.28,
		}
	}
	if measured, ok := canvas.(TextMeasurementCanvas); ok {
		result := measured.MeasureTextMetrics(text, paint)
		if result.Height <= 0 {
			result.Height = result.Ascent + result.Descent
		}
		return result
	}
	size := canvas.MeasureText(text, paint)
	height := max(size.Height, 0)
	return TextMeasurement{
		Width:   size.Width,
		Height:  height,
		Ascent:  height * 0.8,
		Descent: height * 0.2,
	}
}

// InspectTextFontRuns reports concrete font families when the canvas supports
// diagnostics. Other renderers return one explicit unresolved run using the
// first requested family, or an empty family for the system default.
func InspectTextFontRuns(canvas Canvas, text string, paint Paint) []TextFontRun {
	if text == "" {
		return nil
	}
	if diagnostics, ok := canvas.(TextFontDiagnosticsCanvas); ok {
		runs := diagnostics.InspectTextFontRuns(text, paint)
		if len(runs) > 0 {
			return append([]TextFontRun(nil), runs...)
		}
	}
	family := paint.FontFamilyAt(0)
	return []TextFontRun{{
		Text: text, Family: family, Resolved: false,
	}}
}

// DrawTextLayout calls canvas.DrawTextLayout when available and otherwise
// falls back to the standard DrawText implementation.
func DrawTextLayout(canvas Canvas, text string, x, y float32, paint Paint) {
	if canvas == nil {
		return
	}
	if layout, ok := canvas.(TextLayoutCanvas); ok {
		layout.DrawTextLayout(text, x, y, paint)
		return
	}
	canvas.DrawText(text, x, y, paint)
}
