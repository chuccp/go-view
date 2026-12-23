package view

import (
	"testing"
)

func TestParseSVGPathCommands(t *testing.T) {
	path := parseSVGPathData("M10 10 H20 V20 L10 20 Z")
	if path == nil || path.IsEmpty() {
		t.Fatal("empty path")
	}
	bounds, ok := path.Bounds()
	if !ok {
		t.Fatal("no bounds")
	}
	if !near(bounds.Left, 10) || !near(bounds.Right, 20) || !near(bounds.Top, 10) || !near(bounds.Bottom, 20) {
		t.Fatalf("bounds = %+v", bounds)
	}

	arc := parseSVGPathData("M20 11a8 8 0 1 0-2 6")
	arcBounds, ok := arc.Bounds()
	if !ok || arcBounds.Width() < 15 || arcBounds.Height() < 8 {
		t.Fatalf("arc bounds = %+v ok=%v", arcBounds, ok)
	}

	curves := parseSVGPathData("M5 5 q 5 -5 10 0 t 10 0 c 2 2 4 2 6 0 s 4 -2 6 0")
	if curves.IsEmpty() {
		t.Fatal("curve path is empty")
	}
}

func TestSVGCurrentColorStroke(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24" fill="none">
		<rect x="4" y="4" width="16" height="16" stroke="currentColor" stroke-width="2"/>
	</svg>`))
	if len(svg.shapes) != 1 {
		t.Fatalf("shapes = %d", len(svg.shapes))
	}
	canvas := &captureCanvas{}
	svg.Draw(canvas, Rect{Right: 24, Bottom: 24}, Hex("#ff0000"), 1)
	if canvas.img == nil {
		t.Fatal("stroke produced no image")
	}
	if canvas.rect.Left < 2 || canvas.rect.Right > 22 {
		t.Fatalf("stroke bounds = %+v", canvas.rect)
	}
	red := 0
	for y := 0; y < canvas.img.Height; y++ {
		for x := 0; x < canvas.img.Width; x++ {
			pixel := canvas.img.At(x, y)
			if pixel.A > 0 && pixel.R > 200 && pixel.G < 30 {
				red++
			}
		}
	}
	if red == 0 {
		t.Fatal("no currentColor stroke pixels")
	}
}

func TestSVGGradientFill(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24">
		<defs>
			<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="24" y2="0">
				<stop offset="0" stop-color="#ff0000"/>
				<stop offset="1" stop-color="#0000ff"/>
			</linearGradient>
		</defs>
		<rect x="0" y="0" width="24" height="24" fill="url(#g)"/>
	</svg>`))
	canvas := &captureCanvas{}
	svg.Draw(canvas, Rect{Right: 24, Bottom: 24}, RGB(0, 0, 0), 1)
	if canvas.img == nil {
		t.Fatal("gradient produced no image")
	}
	left := canvas.img.At(1, canvas.img.Height/2)
	right := canvas.img.At(canvas.img.Width-2, canvas.img.Height/2)
	if left.R < 220 || left.B > 40 {
		t.Fatalf("left pixel = %+v", left)
	}
	if right.B < 220 || right.R > 40 {
		t.Fatalf("right pixel = %+v", right)
	}
}

func TestSVGDrawScalesToRect(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="#00ff00" d="M0 0H24V24H0Z"/></svg>`))
	canvas := &captureCanvas{}
	svg.Draw(canvas, Rect{Left: 10, Top: 20, Right: 58, Bottom: 68}, Transparent, 1)
	if canvas.img == nil {
		t.Fatal("fill produced no image")
	}
	if !near(canvas.rect.Left, 10) || !near(canvas.rect.Top, 20) || !near(canvas.rect.Right, 58) || !near(canvas.rect.Bottom, 68) {
		t.Fatalf("scaled bounds = %+v", canvas.rect)
	}
}

func TestIconWidgetDrawsCurrentColor(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="currentColor"/></svg>`))
	icon := NewIcon(&testContext{}, svg)
	icon.SetColor(Hex("#ff0000"))
	canvas := &captureCanvas{}
	icon.DrawContent(icon.View, canvas, Rect{Right: 24, Bottom: 24})
	if canvas.img == nil {
		t.Fatal("icon produced no image")
	}
	center := canvas.img.At(canvas.img.Width/2, canvas.img.Height/2)
	if center.R < 240 || center.G > 10 || center.B > 10 || center.A < 240 {
		t.Fatalf("icon center = %+v", center)
	}
}

func TestSVGInheritanceAndFillNone(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 10 10" fill="none" stroke="#00ff00" stroke-width="2">
		<g fill="currentColor">
			<rect x="1" y="1" width="3" height="3"/>
		</g>
		<rect x="6" y="6" width="3" height="3"/>
	</svg>`))
	if len(svg.shapes) != 2 {
		t.Fatalf("shapes = %d", len(svg.shapes))
	}
	if svg.shapes[0].style.fill.none || !svg.shapes[0].style.fill.current {
		t.Fatalf("group fill = %+v", svg.shapes[0].style.fill)
	}
	if !svg.shapes[1].style.fill.none || svg.shapes[1].style.stroke.none {
		t.Fatalf("second shape style = %+v", svg.shapes[1].style)
	}
}

func TestSVGTransform(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 30 30">
		<rect width="10" height="10" fill="#00ff00" transform="translate(5 5) scale(2)"/>
	</svg>`))
	canvas := &captureCanvas{}
	svg.Draw(canvas, Rect{Right: 30, Bottom: 30}, Transparent, 1)
	if canvas.img == nil {
		t.Fatal("transform produced no image")
	}
	if !near(canvas.rect.Left, 5) || !near(canvas.rect.Top, 5) ||
		!near(canvas.rect.Right, 25) || !near(canvas.rect.Bottom, 25) {
		t.Fatalf("transformed bounds = %+v", canvas.rect)
	}

	group := MustParseSVG([]byte(`<svg viewBox="0 0 30 30">
		<g transform="translate(10 0)">
			<rect width="5" height="5" fill="#00ff00"/>
		</g>
	</svg>`))
	groupCanvas := &captureCanvas{}
	group.Draw(groupCanvas, Rect{Right: 30, Bottom: 30}, Transparent, 1)
	if groupCanvas.img == nil || !near(groupCanvas.rect.Left, 10) || !near(groupCanvas.rect.Right, 15) {
		t.Fatalf("group transform bounds = %+v", groupCanvas.rect)
	}
}

func TestSVGStyleSheetClasses(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 10 10">
		<style type="text/css"><![CDATA[
			/* exported by a design tool */
			.base { fill: #ff0000; stroke-width: 2 }
			#special { fill: #00ff00 }
		]]></style>
		<rect id="special" class="base" width="10" height="10"
			fill="#0000ff" style="stroke-width:3"/>
	</svg>`))
	if len(svg.shapes) != 1 {
		t.Fatalf("shapes = %d", len(svg.shapes))
	}
	style := svg.shapes[0].style
	if style.fill.color != Hex("#00ff00") {
		t.Fatalf("class/id fill = %+v", style.fill)
	}
	if !near(style.strokeWidth, 3) {
		t.Fatalf("inline stroke width = %v", style.strokeWidth)
	}
}

func TestSVGGradientStopStyles(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 10 10">
		<style>.stop-a { stop-color: #ff0000 }</style>
		<defs>
			<linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="10" y2="0">
				<stop class="stop-a" offset="0"/>
				<stop offset="1" style="stop-color:#0000ff"/>
			</linearGradient>
		</defs>
		<rect width="10" height="10" fill="url(#g)"/>
	</svg>`))
	if len(svg.shapes) != 1 || svg.shapes[0].style.fill.gradient == nil {
		t.Fatal("missing gradient fill")
	}
	stops := svg.shapes[0].style.fill.gradient.stops
	if len(stops) != 2 {
		t.Fatalf("stops = %d", len(stops))
	}
	if stops[0].Color != Hex("#ff0000") || stops[1].Color != Hex("#0000ff") {
		t.Fatalf("stop colors = %+v / %+v", stops[0].Color, stops[1].Color)
	}
}

func TestSVGStyleAttributeAndGroupOpacity(t *testing.T) {
	svg := MustParseSVG([]byte(`<svg viewBox="0 0 10 10" style="fill:none">
		<g opacity="0.5">
			<g opacity="0.5">
				<rect width="10" height="10" style="fill:#ff0000;stroke:none"/>
			</g>
		</g>
	</svg>`))
	if len(svg.shapes) != 1 {
		t.Fatalf("shapes = %d", len(svg.shapes))
	}
	style := svg.shapes[0].style
	if !near(style.opacity, 0.25) {
		t.Fatalf("opacity = %v", style.opacity)
	}
	if style.fill.current || style.fill.none || style.fill.color != Hex("#ff0000") {
		t.Fatalf("style fill = %+v", style.fill)
	}
	if !style.stroke.none {
		t.Fatalf("style stroke = %+v", style.stroke)
	}
}
