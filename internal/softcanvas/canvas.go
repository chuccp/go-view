package softcanvas

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/chuccp/go-view/view"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

type canvasState struct {
	matrix   view.ProjectiveMatrix
	alpha    float32
	clip     view.Rect
	clipMask []uint8
}

type Canvas struct {
	image         *image.RGBA
	state         canvasState
	stack         []canvasState
	scale         float32
	fallbackFonts []string
	filterFrames  []filterFrame
	layerFrames   []layerFrame
}

var (
	regularFont        = mustFont(goregular.TTF)
	boldFont           = mustFont(gobold.TTF)
	italicFont         = mustFont(goitalic.TTF)
	boldItalicFont     = mustFont(gobolditalic.TTF)
	monoFont           = mustFont(gomono.TTF)
	monoBoldFont       = mustFont(gomonobold.TTF)
	monoItalicFont     = mustFont(gomonoitalic.TTF)
	monoBoldItalicFont = mustFont(gomonobolditalic.TTF)
	faceCache          sync.Map
)

func mustFont(data []byte) *opentype.Font {
	parsed, err := opentype.Parse(data)
	if err != nil {
		panic(err)
	}
	return parsed
}

func NewWithOptions(width, height int, density float32, fallbackFonts []string) *Canvas {
	if width <= 0 || height <= 0 {
		return nil
	}
	if density <= 0 {
		density = 1
	}
	pixelWidth := int(math.Ceil(float64(width) * float64(density)))
	pixelHeight := int(math.Ceil(float64(height) * float64(density)))
	bounds := image.Rect(0, 0, pixelWidth, pixelHeight)
	return &Canvas{
		image: image.NewRGBA(bounds),
		state: canvasState{
			matrix: view.IdentityProjectiveMatrix(),
			alpha:  1,
			clip:   view.Rect{Right: float32(width), Bottom: float32(height)},
		},
		scale:         density,
		fallbackFonts: append([]string(nil), fallbackFonts...),
	}
}

// New creates a pure Go offscreen Canvas. It is shared by the
// headless backend and the experimental Linux X11 backend.
func New(width, height int) *Canvas {
	return NewWithOptions(width, height, 1, nil)
}

func (c *Canvas) Snapshot() *image.RGBA {
	if c == nil || c.image == nil {
		return nil
	}
	result := image.NewRGBA(c.image.Bounds())
	draw.Draw(result, result.Bounds(), c.image, image.Point{}, draw.Src)
	return result
}

func (c *Canvas) Close() {
	if c != nil {
		c.image = nil
		c.stack = nil
	}
}

func (c *Canvas) Save() {
	if c != nil {
		c.stack = append(c.stack, c.state)
	}
}

func (c *Canvas) Restore() {
	if c == nil || len(c.stack) == 0 {
		return
	}
	c.state = c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
}

func (c *Canvas) Translate(dx, dy float32) {
	if c != nil {
		c.state.matrix = c.state.matrix.Multiply(view.ProjectiveFromMatrix(view.TranslationMatrix(dx, dy)))
	}
}

func (c *Canvas) Transform(matrix view.Matrix) {
	if c != nil {
		c.state.matrix = c.state.matrix.Multiply(view.ProjectiveFromMatrix(matrix))
	}
}

// TransformProjective accumulates an arbitrary homography, enabling skew and
// 3D perspective transforms in the headless reference renderer.
func (c *Canvas) TransformProjective(matrix view.ProjectiveMatrix) {
	if c != nil {
		c.state.matrix = c.state.matrix.Multiply(matrix)
	}
}

func (c *Canvas) deviceMatrix() view.ProjectiveMatrix {
	return c.state.matrix.Multiply(view.ProjectiveFromMatrix(view.ScaleMatrix(c.scale, c.scale)))
}

func (c *Canvas) Alpha(alpha float32) {
	if c != nil {
		c.state.alpha *= clamp01(alpha)
	}
}

func (c *Canvas) ClipRect(r view.Rect) {
	if c == nil {
		return
	}
	r = c.state.matrix.TransformRect(r)
	c.state.clip = intersect(c.state.clip, r)
}

func (c *Canvas) ClipRectAxis(r view.Rect, horizontal bool) {
	if c == nil {
		return
	}
	r = c.state.matrix.TransformRect(r)
	if horizontal {
		c.state.clip.Left = max(c.state.clip.Left, r.Left)
		c.state.clip.Right = min(c.state.clip.Right, r.Right)
	} else {
		c.state.clip.Top = max(c.state.clip.Top, r.Top)
		c.state.clip.Bottom = min(c.state.clip.Bottom, r.Bottom)
	}
}

func (c *Canvas) ClipPath(path *view.Path) {
	if c == nil || c.image == nil || path == nil || path.IsEmpty() {
		return
	}
	bounds := c.image.Bounds()
	matrix := c.deviceMatrix()
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	mask := make([]uint8, bounds.Dx()*bounds.Dy())
	previous := c.state.clipMask
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			index := (y-bounds.Min.Y)*bounds.Dx() + (x - bounds.Min.X)
			if previous != nil && (index >= len(previous) || previous[index] == 0) {
				continue
			}
			localX, localY := inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
			if path.ContainsPoint(localX, localY) {
				mask[index] = 255
			}
		}
	}
	c.state.clipMask = mask
}

func (c *Canvas) ClipRoundRect(r view.Rect, radius float32) {
	if c == nil {
		return
	}
	if radius <= 0 {
		c.ClipRect(r)
		return
	}
	c.ClipPath(view.NewPath().AddRoundRect(r, radius))
}

func (c *Canvas) DrawRoundRectRadii(r view.Rect, radii view.CornerRadii, paint view.Paint) {
	if c == nil {
		return
	}
	path := view.RoundedRectRadiiPath(r, radii)
	if paint.StrokeWidth > 0 {
		view.StrokePath(c, path, paint)
	} else {
		view.FillPath(c, path, paint)
	}
}

func (c *Canvas) ClipRoundRectRadii(r view.Rect, radii view.CornerRadii) {
	if c == nil {
		return
	}
	if max(
		max(radii.TopLeftX, radii.TopLeftY),
		max(
			max(radii.TopRightX, radii.TopRightY),
			max(
				max(radii.BottomRightX, radii.BottomRightY),
				max(radii.BottomLeftX, radii.BottomLeftY),
			),
		),
	) <= 0 {
		c.ClipRect(r)
		return
	}
	c.ClipPath(view.RoundedRectRadiiPath(r, radii))
}

func (c *Canvas) DrawRect(r view.Rect, p view.Paint) {
	c.DrawRoundRect(r, 0, p)
}

func (c *Canvas) DrawRoundRect(r view.Rect, radius float32, p view.Paint) {
	if c == nil || p.Color.A == 0 || c.state.alpha <= 0 {
		return
	}
	paint := p.Color.Alpha(c.state.alpha)
	matrix := c.deviceMatrix()
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	bounds := matrix.TransformRect(r)
	clip := scaleRect(c.state.clip, c.scale)
	c.drawCoverage(bounds, clip, inverse, r, radius, p.StrokeWidth, paint)
}

func (c *Canvas) drawCoverage(
	bounds, clip view.Rect,
	inverse view.ProjectiveMatrix,
	localRect view.Rect,
	radius, strokeWidth float32,
	paint view.Color,
) {
	x0 := max(floor(bounds.Left), floor(clip.Left))
	y0 := max(floor(bounds.Top), floor(clip.Top))
	x1 := min(ceil(bounds.Right), ceil(clip.Right))
	y1 := min(ceil(bounds.Bottom), ceil(clip.Bottom))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	halfStroke := strokeWidth / 2
	inner := localRect.Inset(view.Insets{
		Left: strokeWidth, Top: strokeWidth, Right: strokeWidth, Bottom: strokeWidth,
	})
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			localX, localY := inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
			inside := roundedRectDistance(localX, localY, localRect, radius) <= 0
			if strokeWidth > 0 {
				inside = abs(roundedRectDistance(localX, localY, localRect, radius)) <= halfStroke
			} else {
				inside = inside && inner.Width() >= 0 && inner.Height() >= 0
			}
			if inside {
				c.blendPixel(x, y, paint)
			}
		}
	}
}

func containsRounded(x, y int, r view.Rect, radius float32) bool {
	px, py := float32(x)+0.5, float32(y)+0.5
	if px < r.Left || px >= r.Right || py < r.Top || py >= r.Bottom {
		return false
	}
	if radius <= 0 {
		return true
	}
	cx, cy := px, py
	if px < r.Left+radius {
		cx = r.Left + radius
	} else if px > r.Right-radius {
		cx = r.Right - radius
	}
	if py < r.Top+radius {
		cy = r.Top + radius
	} else if py > r.Bottom-radius {
		cy = r.Bottom - radius
	}
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= radius*radius
}

func roundedRectDistance(px, py float32, r view.Rect, radius float32) float32 {
	halfW, halfH := r.Width()/2, r.Height()/2
	cx, cy := r.Left+halfW, r.Top+halfH
	qx, qy := abs(px-cx)-halfW+radius, abs(py-cy)-halfH+radius
	outside := float32(math.Hypot(float64(max(qx, 0)), float64(max(qy, 0))))
	inside := min(max(qx, qy), 0)
	return outside + inside - radius
}

func (c *Canvas) strokeRect(r view.Rect, width float32, paint view.Color, clip view.Rect) {
	width = max(width, 1)
	c.fillRect(view.Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: min(r.Bottom, r.Top+width)}, paint, clip)
	c.fillRect(view.Rect{Left: r.Left, Top: max(r.Top, r.Bottom-width), Right: r.Right, Bottom: r.Bottom}, paint, clip)
	c.fillRect(view.Rect{Left: r.Left, Top: r.Top + width, Right: min(r.Right, r.Left+width), Bottom: max(r.Top+width, r.Bottom-width)}, paint, clip)
	c.fillRect(view.Rect{Left: max(r.Left, r.Right-width), Top: r.Top + width, Right: r.Right, Bottom: max(r.Top+width, r.Bottom-width)}, paint, clip)
}

func (c *Canvas) fillRect(r view.Rect, paint view.Color, clip view.Rect) {
	for y := floor(r.Top); y < ceil(r.Bottom); y++ {
		c.fillHorizontal(floor(r.Left), ceil(r.Right), y, paint, clip)
	}
}

func (c *Canvas) fillHorizontal(left, right, y int, paint view.Color, clip view.Rect) {
	left = max(left, floor(clip.Left))
	right = min(right, ceil(clip.Right))
	if y < floor(clip.Top) || y >= ceil(clip.Bottom) || right <= left {
		return
	}
	for x := left; x < right; x++ {
		c.blendPixel(x, y, paint)
	}
}

func (c *Canvas) DrawText(text string, x, y float32, p view.Paint) {
	c.drawText(text, x, y, p, true)
}

func (c *Canvas) drawText(text string, x, y float32, p view.Paint, resolveOrder bool) {
	if c == nil || text == "" || p.Color.A == 0 || c.state.alpha <= 0 {
		return
	}
	if resolveOrder && needsVisualTextOrder(text) {
		c.drawVisualText(text, x, y, p)
		return
	}
	if p.LetterSpacing != 0 {
		c.drawSpacedText(text, x, y, p)
		return
	}
	size := p.TextSize
	if size <= 0 {
		size = 12
	}
	face := fontFaceForPaint(size*c.scale, p, c.fallbackFonts)
	if face == nil {
		return
	}
	metrics := face.Metrics()
	width := font.MeasureString(face, text).Ceil()
	height := metrics.Ascent.Ceil() + metrics.Descent.Ceil()
	if width <= 0 || height <= 0 {
		return
	}
	top := metrics.Ascent.Ceil()
	x = view.AlignedTextX(x, float32(width)/c.scale, p.Align)
	temp := image.NewRGBA(image.Rect(0, 0, width+4, height+4))
	drawer := font.Drawer{
		Dst: temp,
		Src: image.NewUniform(color.NRGBA{
			R: p.Color.R, G: p.Color.G, B: p.Color.B,
			A: p.Color.A,
		}),
		Face: face,
		Dot:  fixed.P(2, top),
	}
	drawer.DrawString(text)
	sourceRect := view.Rect{
		Left:   x - 2/c.scale,
		Top:    y - float32(top)/c.scale,
		Right:  x - 2/c.scale + float32(temp.Bounds().Dx())/c.scale,
		Bottom: y - float32(top)/c.scale + float32(temp.Bounds().Dy())/c.scale,
	}
	c.drawImageSource(temp, sourceRect)
}

func (c *Canvas) MeasureText(text string, p view.Paint) view.Size {
	measured := c.MeasureTextMetrics(text, p)
	return view.Size{Width: measured.Width, Height: measured.Height}
}

// MeasureTextMetrics reports the same shaped width and total height as
// MeasureText together with the real font ascent and descent.
func (c *Canvas) MeasureTextMetrics(
	text string,
	p view.Paint,
) view.TextMeasurement {
	if p.LetterSpacing != 0 {
		spacing := p.LetterSpacing
		plain := p
		plain.LetterSpacing = 0
		clusters := view.TextClusters(text)
		var width float32
		var height float32
		var ascent float32
		var descent float32
		for index, cluster := range clusters {
			measured := c.MeasureTextMetrics(cluster, plain)
			width += measured.Width
			height = max(height, measured.Height)
			ascent = max(ascent, measured.Ascent)
			descent = max(descent, measured.Descent)
			if index > 0 {
				width += spacing
			}
		}
		return view.TextMeasurement{
			Width: max(width, 0), Height: height,
			Ascent: ascent, Descent: descent,
		}
	}
	size := p.TextSize
	if size <= 0 {
		size = 12
	}
	face := fontFaceForPaint(size*c.scale, p, c.fallbackFonts)
	if face == nil {
		return view.TextMeasurement{
			Width:   float32(len([]rune(text))) * size * 0.6,
			Height:  size * 1.4,
			Ascent:  size * 1.12,
			Descent: size * 0.28,
		}
	}
	metrics := face.Metrics()
	ascent := float32(metrics.Ascent.Ceil()) / c.scale
	descent := float32(metrics.Descent.Ceil()) / c.scale
	return view.TextMeasurement{
		Width:  float32(font.MeasureString(face, text).Ceil()) / c.scale,
		Height: ascent + descent,
		Ascent: ascent, Descent: descent,
	}
}

// InspectTextFontRuns reports the concrete face selected for each visible
// grapheme cluster, including configured fallback families and the system
// fallback used for missing glyphs.
func (c *Canvas) InspectTextFontRuns(
	text string,
	p view.Paint,
) []view.TextFontRun {
	if c == nil || text == "" {
		return nil
	}
	size := p.TextSize
	if size <= 0 {
		size = 12
	}
	face := fontFaceForPaint(size*c.scale, p, c.fallbackFonts)
	fallback, ok := face.(*fallbackFace)
	if !ok || fallback == nil {
		return []view.TextFontRun{{
			Text: text, Family: "system-default", Resolved: false,
		}}
	}
	runs := make([]view.TextFontRun, 0, len(view.VisualTextClusters(text)))
	for _, cluster := range view.VisualTextClusters(text) {
		runes := []rune(cluster.Text)
		if len(runes) == 0 {
			continue
		}
		family := fallback.familyFor(runes[0])
		if len(runs) > 0 && runs[len(runs)-1].Family == family {
			runs[len(runs)-1].Text += cluster.Text
			continue
		}
		runs = append(runs, view.TextFontRun{
			Text: cluster.Text, Family: family, Resolved: true,
		})
	}
	return runs
}

func (c *Canvas) drawSpacedText(text string, x, y float32, paint view.Paint) {
	visual := view.VisualTextClusters(text)
	clusters := make([]string, len(visual))
	for index, cluster := range visual {
		clusters[index] = cluster.Text
	}
	plain := paint
	plain.LetterSpacing = 0
	widths := make([]float32, len(clusters))
	total := float32(0)
	for index, cluster := range clusters {
		widths[index] = c.MeasureText(cluster, plain).Width
		total += widths[index]
		if index > 0 {
			total += paint.LetterSpacing
		}
	}
	cursor := view.AlignedTextX(x, max(total, 0), paint.Align)
	plain.Align = view.Start
	for index, cluster := range clusters {
		if index > 0 {
			cursor += paint.LetterSpacing
		}
		c.drawText(cluster, cursor, y, plain, false)
		cursor += widths[index]
	}
}

func needsVisualTextOrder(text string) bool {
	for _, cluster := range view.VisualTextClusters(text) {
		if cluster.RightToLeft {
			return true
		}
	}
	return false
}

func (c *Canvas) drawVisualText(text string, x, y float32, paint view.Paint) {
	c.drawSpacedText(text, x, y, paint)
}

func (c *Canvas) DrawImage(img *view.Image, r view.Rect, p view.Paint) {
	if c == nil || img == nil || img.Width <= 0 || img.Height <= 0 ||
		len(img.Pix) < img.Width*img.Height*4 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	opacity := float32(1)
	if p.Color.A != 0 {
		opacity = float32(p.Color.A) / 255
	}
	opacity *= c.state.alpha
	if opacity <= 0 {
		return
	}
	source := &rgbaImage{width: img.Width, height: img.Height, pix: img.Pix}
	matrix := c.deviceMatrix()
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	bounds := matrix.TransformRect(r)
	clip := rectToImage(scaleRect(c.state.clip, c.scale))
	intersection := intersectImage(rectToImage(bounds), clip)
	for y := intersection.Min.Y; y < intersection.Max.Y; y++ {
		for x := intersection.Min.X; x < intersection.Max.X; x++ {
			localX, localY := inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
			if localX < r.Left || localY < r.Top || localX >= r.Right || localY >= r.Bottom {
				continue
			}
			u := (localX-r.Left)/(r.Right-r.Left)*float32(img.Width) - 0.5
			v := (localY-r.Top)/(r.Bottom-r.Top)*float32(img.Height) - 0.5
			sr, sg, sb, sa := sampleImageBilinear(source, u, v)
			if sa <= 0 {
				continue
			}
			c.blendPixel(x, y, view.Color{
				R: uint8(sr + 0.5), G: uint8(sg + 0.5), B: uint8(sb + 0.5),
				A: uint8(float64(sa)*float64(opacity) + 0.5),
			})
		}
	}
}

func (c *Canvas) drawImageSource(source *image.RGBA, r view.Rect) {
	img := &view.Image{
		Width: source.Bounds().Dx(), Height: source.Bounds().Dy(),
		Pix: source.Pix,
	}
	c.DrawImage(img, r, view.Paint{})
}

func sampleImageBilinear(source image.Image, x, y float32) (r, g, b, a float64) {
	x0, y0 := floor(x), floor(y)
	tx, ty := float64(x-float32(x0)), float64(y-float32(y0))
	px := [4]int{x0, x0 + 1, x0, x0 + 1}
	py := [4]int{y0, y0, y0 + 1, y0 + 1}
	wx := [4]float64{1 - tx, tx, 1 - tx, tx}
	wy := [4]float64{1 - ty, 1 - ty, ty, ty}
	bounds := source.Bounds()
	for i := 0; i < 4; i++ {
		sx, sy := px[i], py[i]
		if sx < bounds.Min.X {
			sx = bounds.Min.X
		} else if sx >= bounds.Max.X {
			sx = bounds.Max.X - 1
		}
		if sy < bounds.Min.Y {
			sy = bounds.Min.Y
		} else if sy >= bounds.Max.Y {
			sy = bounds.Max.Y - 1
		}
		nrgba := color.NRGBAModel.Convert(source.At(sx, sy)).(color.NRGBA)
		weight := wx[i] * wy[i] * float64(nrgba.A)
		r += float64(nrgba.R) * weight
		g += float64(nrgba.G) * weight
		b += float64(nrgba.B) * weight
		a += weight
	}
	if a <= 0 {
		return 0, 0, 0, 0
	}
	return r / a, g / a, b / a, a
}

func clamp01(value float32) float32 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func abs(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func (c *Canvas) blendImage(source *image.RGBA, destination image.Point, clip view.Rect) {
	size := source.Bounds().Size()
	clipRect := rectToImage(clip).Intersect(image.Rectangle{
		Min: destination,
		Max: destination.Add(image.Pt(size.X, size.Y)),
	})
	for y := clipRect.Min.Y; y < clipRect.Max.Y; y++ {
		for x := clipRect.Min.X; x < clipRect.Max.X; x++ {
			sourceColor := source.RGBAAt(x-destination.X, y-destination.Y)
			if sourceColor.A == 0 {
				continue
			}
			c.blendPixel(x, y, view.Color{R: sourceColor.R, G: sourceColor.G, B: sourceColor.B, A: sourceColor.A})
		}
	}
}

type headlessFaceKey struct {
	size      int
	bold      bool
	italic    bool
	monospace bool
	families  *view.FontFamilySet
	family    string
	fallback  string
}

// fallbackFace draws from the embedded Go font and switches to a system font
// for runes the primary font lacks, such as CJK. ASCII stays on the fast path
// without locking.
type fallbackFace struct {
	primary       font.Face
	primaryFont   *opentype.Font
	primaryFamily string
	chain         []font.Face
	chainFamilies []string
	size          float32
	bold          bool
	paths         []string

	mu             sync.Mutex
	fallback       font.Face
	fallbackFamily string
	loaded         bool
	resolved       map[rune]font.Face
}

func (f *fallbackFace) faceFor(r rune) font.Face {
	if len(f.chain) == 0 && r < 0x80 {
		return f.primary
	}
	f.mu.Lock()
	if resolved, ok := f.resolved[r]; ok {
		f.mu.Unlock()
		return resolved
	}
	selected := f.primary
	if !faceHasGlyph(selected, r) {
		for _, candidate := range f.chain {
			if faceHasGlyph(candidate, r) {
				selected = candidate
				break
			}
		}
	}
	if selected == f.primary && !faceHasGlyph(f.primary, r) {
		f.loadFallbackLocked()
		if f.fallback != nil && faceHasGlyph(f.fallback, r) {
			selected = f.fallback
		}
	}
	if f.resolved == nil {
		f.resolved = make(map[rune]font.Face)
	}
	f.resolved[r] = selected
	f.mu.Unlock()
	return selected
}

func (f *fallbackFace) familyFor(r rune) string {
	selected := f.faceFor(r)
	if selected == f.primary {
		return f.primaryFamily
	}
	for index, candidate := range f.chain {
		if selected == candidate && index < len(f.chainFamilies) {
			return f.chainFamilies[index]
		}
	}
	f.mu.Lock()
	family := f.fallbackFamily
	f.mu.Unlock()
	if family == "" {
		return "system-fallback"
	}
	return family
}

func faceHasGlyph(face font.Face, r rune) bool {
	if face == nil {
		return false
	}
	_, ok := face.GlyphAdvance(r)
	return ok
}

func (f *fallbackFace) loadFallbackLocked() {
	if f.loaded {
		return
	}
	f.loaded = true
	parsed := loadFallbackFont(f.paths, f.bold)
	if parsed == nil {
		return
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    float64(f.size),
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err == nil {
		f.fallback = face
		var buffer sfnt.Buffer
		if family, nameErr := parsed.Name(&buffer, sfnt.NameIDFamily); nameErr == nil {
			f.fallbackFamily = strings.TrimSpace(family)
		}
	}
}

func (f *fallbackFace) Close() error {
	f.mu.Lock()
	faces := append([]font.Face(nil), f.chain...)
	if f.fallback != nil {
		faces = append(faces, f.fallback)
		f.fallback = nil
	}
	f.mu.Unlock()
	for _, face := range faces {
		if face != nil {
			_ = face.Close()
		}
	}
	return f.primary.Close()
}

func (f *fallbackFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.faceFor(r).Glyph(dot, r)
}

func (f *fallbackFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.faceFor(r).GlyphBounds(r)
}

func (f *fallbackFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return f.faceFor(r).GlyphAdvance(r)
}

func (f *fallbackFace) Kern(r0, r1 rune) fixed.Int26_6 {
	first := f.faceFor(r0)
	if first != f.faceFor(r1) {
		return 0
	}
	return first.Kern(r0, r1)
}

func (f *fallbackFace) Metrics() font.Metrics {
	return f.primary.Metrics()
}

func fontFace(size float32, bold, italic, monospace bool, fallbackFonts []string) font.Face {
	return fontFaceForPaint(size, view.Paint{
		Bold:      bold,
		Italic:    italic,
		Monospace: monospace,
	}, fallbackFonts)
}

func fontFaceForPaint(
	size float32,
	paint view.Paint,
	fallbackFonts []string,
) font.Face {
	if size <= 0 {
		size = 12
	}
	fallbackKey := strings.Join(fallbackFonts, "\x00")
	key := headlessFaceKey{
		size:      int(math.Round(float64(size))),
		bold:      paint.Bold,
		italic:    paint.Italic,
		monospace: paint.Monospace,
		families:  paint.FontFamilies,
		family:    "",
		fallback:  fallbackKey,
	}
	if paint.FontFamilies == nil {
		key.family = paint.FontFamily
	}
	if cached, ok := faceCache.Load(key); ok {
		return cached.(font.Face)
	}
	builtinParsed := builtinFont(paint.Monospace, paint.Bold, paint.Italic)
	var configured []struct {
		parsed *opentype.Font
		face   font.Face
		family string
	}
	addParsed := func(parsed *opentype.Font, family string) {
		if parsed == nil {
			return
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
			Size:    float64(size),
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err == nil {
			configured = append(configured, struct {
				parsed *opentype.Font
				face   font.Face
				family string
			}{parsed: parsed, face: face, family: family})
		}
	}
	for index := 0; index < paint.FontFamilyCount(); index++ {
		family := paint.FontFamilyAt(index)
		switch normalizeFontFamilyName(family) {
		case "sansserif", "systemui", "ui":
			addParsed(builtinFont(false, paint.Bold, paint.Italic), "Go")
		case "monospace":
			addParsed(builtinFont(true, paint.Bold, paint.Italic), "Go Mono")
		default:
			addParsed(
				lookupSystemFont(family, paint.Bold, paint.Italic),
				strings.TrimSpace(family),
			)
		}
	}
	primaryParsed := builtinParsed
	var primary font.Face
	var chain []font.Face
	var chainFamilies []string
	primaryFamily := builtinFontFamily(paint.Monospace)
	if len(configured) > 0 {
		primaryParsed = configured[0].parsed
		primary = configured[0].face
		primaryFamily = configured[0].family
		for _, candidate := range configured[1:] {
			chain = append(chain, candidate.face)
			chainFamilies = append(chainFamilies, candidate.family)
		}
	}
	if primary == nil {
		var err error
		primary, err = opentype.NewFace(primaryParsed, &opentype.FaceOptions{
			Size:    float64(size),
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			return nil
		}
	} else {
		builtinFace, err := opentype.NewFace(builtinParsed, &opentype.FaceOptions{
			Size:    float64(size),
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err == nil {
			chain = append(chain, builtinFace)
			chainFamilies = append(chainFamilies, builtinFontFamily(paint.Monospace))
		}
	}
	face := &fallbackFace{
		primary:       primary,
		primaryFont:   primaryParsed,
		primaryFamily: primaryFamily,
		chain:         chain,
		chainFamilies: chainFamilies,
		size:          size,
		bold:          paint.Bold,
		paths:         append([]string(nil), fallbackFonts...),
	}
	faceCache.Store(key, font.Face(face))
	return face
}

func builtinFontFamily(monospace bool) string {
	if monospace {
		return "Go Mono"
	}
	return "Go"
}

func builtinFont(monospace, bold, italic bool) *opentype.Font {
	switch {
	case monospace && bold && italic:
		return monoBoldItalicFont
	case monospace && bold:
		return monoBoldFont
	case monospace && italic:
		return monoItalicFont
	case monospace:
		return monoFont
	case bold && italic:
		return boldItalicFont
	case bold:
		return boldFont
	case italic:
		return italicFont
	default:
		return regularFont
	}
}

var fallbackFontCache = struct {
	sync.Mutex
	fonts map[string]*opentype.Font
	data  map[string][]byte
}{
	fonts: make(map[string]*opentype.Font),
	data:  make(map[string][]byte),
}

// loadFallbackFont returns a system font containing CJK glyphs, preferring the
// caller's files and then platform defaults. The returned font and its source
// bytes stay alive for the process lifetime.
func loadFallbackFont(paths []string, bold bool) *opentype.Font {
	candidates := append([]string(nil), paths...)
	candidates = append(candidates, defaultFallbackFontPaths(bold)...)
	key := fmt.Sprintf("%t:%s", bold, strings.Join(candidates, "\x00"))
	fallbackFontCache.Lock()
	defer fallbackFontCache.Unlock()
	if font, ok := fallbackFontCache.fonts[key]; ok {
		return font
	}
	seen := make(map[string]bool, len(candidates))
	for _, path := range candidates {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		collection, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		var chosen *opentype.Font
		for i := 0; i < collection.NumFonts(); i++ {
			font, err := collection.Font(i)
			if err != nil {
				continue
			}
			if chosen == nil {
				chosen = font
			}
			if glyph, err := font.GlyphIndex(nil, '中'); err == nil && glyph != 0 {
				chosen = font
				break
			}
		}
		if chosen != nil {
			fallbackFontCache.fonts[key] = chosen
			fallbackFontCache.data[key] = data
			return chosen
		}
	}
	fallbackFontCache.fonts[key] = nil
	return nil
}

func defaultFallbackFontPaths(bold bool) []string {
	switch runtime.GOOS {
	case "windows":
		dir := os.Getenv("WINDIR")
		if dir == "" {
			dir = `C:\Windows`
		}
		dir = filepath.Join(dir, "Fonts")
		var names []string
		if bold {
			names = append(names, "msyhbd.ttc", "msyh.ttc")
		} else {
			names = append(names, "msyh.ttc")
		}
		names = append(names, "simhei.ttf", "simsun.ttc", "Deng.ttf")
		paths := make([]string, 0, len(names))
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, name))
		}
		return paths
	case "linux":
		if bold {
			return []string{
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			}
		}
		return []string{
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
		}
	default:
		return nil
	}
}

func (c *Canvas) blendPixel(x, y int, paint view.Color) {
	if c == nil || c.image == nil {
		return
	}
	if c.state.clipMask != nil {
		index := (y-c.image.Bounds().Min.Y)*c.image.Bounds().Dx() +
			(x - c.image.Bounds().Min.X)
		if index < 0 || index >= len(c.state.clipMask) || c.state.clipMask[index] == 0 {
			return
		}
	}
	blend(c.image, x, y, paint)
}

func blend(img *image.RGBA, x, y int, paint view.Color) {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() || paint.A == 0 {
		return
	}
	offset := img.PixOffset(x, y)
	sa := uint32(paint.A)
	da := uint32(img.Pix[offset+3])
	inv := 255 - sa
	outA := sa + (da*inv+127)/255
	if outA == 0 {
		return
	}
	img.Pix[offset] = uint8((uint32(paint.R)*sa + uint32(img.Pix[offset])*da*inv/255 + outA/2) / outA)
	img.Pix[offset+1] = uint8((uint32(paint.G)*sa + uint32(img.Pix[offset+1])*da*inv/255 + outA/2) / outA)
	img.Pix[offset+2] = uint8((uint32(paint.B)*sa + uint32(img.Pix[offset+2])*da*inv/255 + outA/2) / outA)
	img.Pix[offset+3] = uint8(outA)
}

type rgbaImage struct {
	width  int
	height int
	pix    []byte
}

func (i *rgbaImage) ColorModel() color.Model { return color.NRGBAModel }
func (i *rgbaImage) Bounds() image.Rectangle { return image.Rect(0, 0, i.width, i.height) }
func (i *rgbaImage) At(x, y int) color.Color {
	if x < 0 || y < 0 || x >= i.width || y >= i.height {
		return color.NRGBA{}
	}
	offset := (y*i.width + x) * 4
	return color.NRGBA{R: i.pix[offset], G: i.pix[offset+1], B: i.pix[offset+2], A: i.pix[offset+3]}
}

func offsetRect(r view.Rect, dx, dy float32) view.Rect {
	r.Left += dx
	r.Right += dx
	r.Top += dy
	r.Bottom += dy
	return r
}

func scaleRect(r view.Rect, scale float32) view.Rect {
	if scale == 1 || scale <= 0 {
		return r
	}
	return view.Rect{
		Left:   r.Left * scale,
		Top:    r.Top * scale,
		Right:  r.Right * scale,
		Bottom: r.Bottom * scale,
	}
}

func intersect(a, b view.Rect) view.Rect {
	return view.Rect{
		Left:   max(a.Left, b.Left),
		Top:    max(a.Top, b.Top),
		Right:  min(a.Right, b.Right),
		Bottom: min(a.Bottom, b.Bottom),
	}
}

func rectToImage(r view.Rect) image.Rectangle {
	return image.Rect(floor(r.Left), floor(r.Top), ceil(r.Right), ceil(r.Bottom))
}

func intersectImage(a, b image.Rectangle) image.Rectangle {
	return a.Intersect(b)
}

func floor(value float32) int {
	return int(math.Floor(float64(value)))
}

func ceil(value float32) int {
	return int(math.Ceil(float64(value)))
}
