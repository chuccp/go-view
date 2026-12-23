package view

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"
)

func paintSurfaceView(t *testing.T, configure func(*View)) *fakeCanvas {
	t.Helper()
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	view := NewView(ctx)
	view.SetSize(100, 50)
	configure(view)
	root.AddView(view)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)
	return canvas
}

func TestBackgroundLayersReplaceLegacyFillAndPaintInOrder(t *testing.T) {
	legacy := RGB(255, 0, 0)
	blue := RGB(0, 0, 255)
	gradient := &LinearGradient{
		From: Point{X: 0, Y: 0},
		To:   Point{X: 100, Y: 0},
		Stops: []GradientStop{
			{Offset: 0, Color: RGB(0, 255, 0)},
			{Offset: 1, Color: RGB(255, 255, 0)},
		},
	}
	canvas := paintSurfaceView(t, func(view *View) {
		view.SetBackgroundColor(legacy)
		view.SetRadius(10)
		view.SetBackgroundLayers(
			ColorBackground{Color: blue},
			LinearGradientBackground{Gradient: gradient},
		)
	})
	legacyFound := false
	blueIndex, gradientIndex := -1, -1
	for index, call := range canvas.calls {
		if call.op == "round" && call.paint.Color == legacy {
			legacyFound = true
		}
		if call.op == "round" && call.paint.Color == blue {
			blueIndex = index
		}
		if call.op == "image" && gradientIndex < 0 && blueIndex >= 0 {
			gradientIndex = index
		}
	}
	if legacyFound {
		t.Fatal("legacy fill was painted below replacement background layers")
	}
	if blueIndex < 0 || gradientIndex < blueIndex {
		t.Fatalf("background layer order = blue:%d gradient:%d calls=%#v", blueIndex, gradientIndex, canvas.calls)
	}
}

func TestBoxBorderPaintsIndependentEdges(t *testing.T) {
	top, left := RGB(255, 0, 0), RGB(0, 255, 0)
	canvas := paintSurfaceView(t, func(view *View) {
		view.SetBoxBorder(&BoxBorder{
			Edges: BorderEdges{
				Widths: Insets{Left: 3, Top: 2},
				Colors: BorderColors{
					Left: left, Top: top,
				},
			},
			Radii: UniformCornerRadii(8),
		})
	})
	topFound, leftFound := false, false
	for _, call := range canvas.calls {
		if call.op != "rect" {
			continue
		}
		topFound = topFound || call.paint.Color == top
		leftFound = leftFound || call.paint.Color == left
	}
	if !topFound || !leftFound {
		t.Fatalf("independent border edges top=%v left=%v", topFound, leftFound)
	}
}

func TestOutsideUniformBoxBorderExpandsStrokeAndVisualBounds(t *testing.T) {
	color := RGB(220, 40, 30)
	view := NewView(&testContext{})
	view.SetSize(100, 50)
	view.measuredW, view.measuredH = 100, 50
	view.SetBoxBorder(&BoxBorder{
		Edges: BorderEdges{
			Widths: Insets{Left: 4, Top: 4, Right: 4, Bottom: 4},
			Colors: BorderColors{
				Left: color, Top: color, Right: color, Bottom: color,
			},
		},
		Radii:   UniformCornerRadii(10),
		Outside: true,
	})
	canvas := &fakeCanvas{}
	view.drawSelf(canvas)
	found := false
	for _, call := range canvas.calls {
		if call.op == "round" && call.paint.StrokeWidth == 4 && call.paint.Color == color {
			found = true
			if call.rect != (Rect{Left: -2, Top: -2, Right: 102, Bottom: 52}) {
				t.Fatalf("outside stroke center bounds = %+v", call.rect)
			}
		}
	}
	if !found {
		t.Fatalf("outside uniform border was not stroked: %#v", canvas.calls)
	}
	if bounds := view.visualBoundsLocal(); bounds.Left > -4 || bounds.Top > -4 ||
		bounds.Right < 104 || bounds.Bottom < 54 {
		t.Fatalf("outside border did not expand visual bounds: %+v", bounds)
	}
}

func TestOutsideIndependentBoxBorderUsesExpandedRoundedClip(t *testing.T) {
	canvas := paintSurfaceView(t, func(view *View) {
		view.SetBoxBorder(&BoxBorder{
			Edges: BorderEdges{
				Widths: Insets{Left: 2, Top: 3, Right: 4, Bottom: 5},
				Colors: BorderColors{
					Left: RGB(1, 2, 3), Top: RGB(4, 5, 6),
					Right: RGB(7, 8, 9), Bottom: RGB(10, 11, 12),
				},
			},
			Radii:   UniformCornerRadii(8),
			Outside: true,
		})
	})
	foundClip, foundEdges := false, 0
	for _, call := range canvas.calls {
		if call.op == "clip-round-round" &&
			call.rect == (Rect{Left: -2, Top: -3, Right: 104, Bottom: 55}) {
			foundClip = true
		}
		if call.op == "rect" {
			switch call.paint.Color {
			case RGB(1, 2, 3), RGB(4, 5, 6), RGB(7, 8, 9), RGB(10, 11, 12):
				foundEdges++
			}
		}
	}
	if !foundClip || foundEdges != 4 {
		t.Fatalf("outside independent border clip=%v edges=%d calls=%#v",
			foundClip, foundEdges, canvas.calls)
	}
}

func TestExplicitOuterAndInsetShadows(t *testing.T) {
	shadowColor := RGBA(0, 0, 0, 0.4)
	canvas := paintSurfaceView(t, func(view *View) {
		view.SetSize(100, 50)
		view.SetRadius(8)
		view.SetBackgroundLayers(ColorBackground{Color: RGB(255, 255, 255)})
		view.SetShadows(
			Shadow{OffsetX: 4, OffsetY: 5, Blur: 6, Spread: 2, Color: shadowColor},
			Shadow{OffsetY: 2, Blur: 3, Inset: true, Color: shadowColor},
		)
	})
	outer, inset := false, false
	for _, call := range canvas.calls {
		if call.op != "round" {
			continue
		}
		if call.paint.Color.A > 0 && call.paint.StrokeWidth == 0 &&
			call.rect.Width() > 104 {
			outer = true
		}
		if call.paint.StrokeWidth > 0 && call.paint.Color.A > 0 {
			inset = true
		}
	}
	if !outer || !inset {
		t.Fatalf("explicit shadows outer=%v inset=%v", outer, inset)
	}

	view := NewView(&testContext{})
	view.SetShadows(Shadow{OffsetX: 4, OffsetY: 5, Blur: 6, Spread: 2})
	if overflow := shadowOverflow(view.shadows); overflow != 13 {
		t.Fatalf("shadow overflow = %v, want 13", overflow)
	}
}

func TestBackgroundAndShadowsSurviveSceneReplay(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	view := NewView(ctx)
	view.SetBackgroundLayers(ColorBackground{Color: RGB(10, 20, 30)})
	view.SetShadows(Shadow{Blur: 4, Color: RGBA(0, 0, 0, 0.3)})
	host.SetContentView(view)
	host.Paint(&fakeCanvas{})
	replay := &fakeCanvas{}
	host.Paint(replay)
	background, shadow := false, false
	for _, call := range replay.calls {
		if call.op == "round" || call.op == "rect" {
			background = background || call.paint.Color == RGB(10, 20, 30)
			shadow = shadow || (call.paint.Color.A > 0 &&
				call.paint.Color != RGB(10, 20, 30) && call.rect.Width() > 120)
		}
	}
	if !background || !shadow {
		t.Fatalf("scene replay background=%v shadow=%v", background, shadow)
	}
}

func TestSurfaceMutatorsReRecordLocalCommands(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	view := NewView(ctx)
	view.SetSize(100, 60)
	host.SetContentView(view)
	host.Paint(&fakeCanvas{})

	view.SetBackgroundLayers(ColorBackground{Color: RGB(10, 20, 30)})
	view.SetBoxBorder(&BoxBorder{
		Edges: BorderEdges{
			Widths: Insets{Left: 2, Top: 2, Right: 2, Bottom: 2},
			Colors: BorderColors{
				Left: RGB(1, 2, 3), Top: RGB(1, 2, 3),
				Right: RGB(1, 2, 3), Bottom: RGB(1, 2, 3),
			},
		},
		Radii: UniformCornerRadii(8),
	})
	view.SetCornerRadii(UniformCornerRadii(12))
	view.SetShadows(Shadow{OffsetY: 3, Blur: 4, Color: RGBA(0, 0, 0, 0.3)})
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	fill, border, shadow := false, false, false
	for _, call := range canvas.calls {
		if call.op == "round" || call.op == "rect" {
			fill = fill || call.paint.Color == RGB(10, 20, 30)
			border = border || call.paint.Color == RGB(1, 2, 3)
			shadow = shadow || (call.paint.Color.A > 0 &&
				call.paint.Color != RGB(10, 20, 30) &&
				call.rect.Width() > 100)
		}
	}
	if !fill || !border || !shadow {
		t.Fatalf("surface mutations retained stale commands: fill=%v border=%v shadow=%v calls=%#v",
			fill, border, shadow, canvas.calls)
	}
}

func TestRadialAndAngularBackgroundsProduceRetainedImages(t *testing.T) {
	stops := []GradientStop{
		{Offset: 0, Color: RGB(255, 0, 0)},
		{Offset: 1, Color: RGB(0, 0, 255)},
	}
	layers := []BackgroundLayer{
		RadialGradientBackground{
			Center: Point{X: 32, Y: 20}, Radius: 40, Stops: stops,
		},
		AngularGradientBackground{
			Center: Point{X: 32, Y: 20}, Stops: stops,
		},
	}
	for _, layer := range layers {
		canvas := &fakeCanvas{}
		layer.drawBackground(
			canvas, Rect{Right: 64, Bottom: 40}, 8, 1,
		)
		found := false
		for _, call := range canvas.calls {
			if call.op == "image" && call.rect == (Rect{Right: 64, Bottom: 40}) {
				found = true
			}
		}
		if !found {
			t.Fatalf("%T did not draw a retained image: %#v", layer, canvas.calls)
		}
	}
	if got := sampleGradient(stops, 0.5); got.R != 128 || got.G != 0 || got.B != 128 || got.A != 255 {
		t.Fatalf("mid gradient color = %+v", got)
	}
}

func TestGradientBackgroundCopiesMutableStopSlice(t *testing.T) {
	view := NewView(&testContext{})
	stops := []GradientStop{
		{Offset: 0, Color: RGB(255, 0, 0)},
		{Offset: 1, Color: RGB(0, 0, 255)},
	}
	layer := RadialGradientBackground{Stops: stops}
	view.SetBackgroundLayers(layer)
	stops[0].Color = RGB(0, 255, 0)
	stored := view.backgroundLayers[0].(RadialGradientBackground)
	if stored.Stops[0].Color != RGB(255, 0, 0) {
		t.Fatalf("stored stops were mutated through caller slice: %#v", stored.Stops)
	}
}

func TestImageBackgroundCropIsRetainedAndResolvedFromResources(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	source.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	source.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	source.SetNRGBA(2, 0, color.NRGBA{B: 255, A: 255})
	source.SetNRGBA(3, 0, color.NRGBA{R: 255, G: 255, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	resources, err := LoadResources(fstest.MapFS{
		"drawable/sample.png": &fstest.MapFile{Data: encoded.Bytes()},
		"drawable/cropped.xml": &fstest.MapFile{Data: []byte(
			`<background><image src="@drawable/sample" crop="25%,0%,75%,100%" /></background>`,
		)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<View background="@background/cropped" />`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	layer, ok := root.backgroundLayers[0].(ImageBackground)
	if !ok {
		t.Fatalf("background layer = %T", root.backgroundLayers[0])
	}
	if layer.Crop != (ImageCrop{}) || layer.Image == nil ||
		layer.Image.Width != 2 || layer.Image.Height != 2 {
		t.Fatalf("retained crop = %+v image=%+v", layer.Crop, layer.Image)
	}
	pixel := RGB(
		layer.Image.Pix[0],
		layer.Image.Pix[1],
		layer.Image.Pix[2],
	)
	if pixel != RGB(0, 255, 0) {
		t.Fatalf("first cropped pixel = %+v, want green", pixel)
	}

	if _, err := LoadResources(fstest.MapFS{
		"drawable/sample.png": &fstest.MapFile{Data: encoded.Bytes()},
		"drawable/bad.xml": &fstest.MapFile{Data: []byte(
			`<background><image src="@drawable/sample" crop="80%,0%,20%,100%" /></background>`,
		)},
	}); err == nil || !strings.Contains(err.Error(), "ordered rectangle") {
		t.Fatalf("invalid crop error = %v", err)
	}
}

type radiiCaptureCanvas struct {
	fakeCanvas
	radii CornerRadii
	clip  CornerRadii
}

func (c *radiiCaptureCanvas) DrawRoundRectRadii(
	rect Rect,
	radii CornerRadii,
	paint Paint,
) {
	c.radii = radii
	c.DrawRoundRect(rect, maxRadius(radii), paint)
}

func (c *radiiCaptureCanvas) ClipRoundRectRadii(rect Rect, radii CornerRadii) {
	c.clip = radii
	c.record("clip-round-round", "", rect, Paint{})
}

func TestIndependentCornerRadiiUseRetainedCanvasContract(t *testing.T) {
	radii := CornerRadii{
		TopLeftX: 12, TopLeftY: 4,
		TopRightX: 2, TopRightY: 8,
		BottomRightX: 16, BottomRightY: 6,
		BottomLeftX: 1, BottomLeftY: 1,
	}
	canvas := &radiiCaptureCanvas{}
	DrawRoundRectRadii(
		canvas,
		Rect{Right: 100, Bottom: 50},
		radii,
		Paint{Color: RGB(1, 2, 3)},
	)
	if canvas.radii != radii {
		t.Fatalf("captured radii = %+v, want %+v", canvas.radii, radii)
	}

	normalized := NormalizeCornerRadii(
		Rect{Right: 20, Bottom: 10},
		CornerRadii{
			TopLeftX: 15, TopLeftY: 8,
			TopRightX: 15, TopRightY: 8,
			BottomRightX: 15, BottomRightY: 8,
			BottomLeftX: 15, BottomLeftY: 8,
		},
	)
	if normalized.TopLeftX+normalized.TopRightX > 20 ||
		normalized.TopLeftY+normalized.BottomLeftY > 10 {
		t.Fatalf("normalized corner radii exceed bounds: %+v", normalized)
	}
}

func TestDeclarativeBackgroundResourceBuildsOrderedLayers(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"values/colors.xml": &fstest.MapFile{Data: []byte(
			`<resources><color name="panel">#ff203040</color></resources>`,
		)},
		"drawable/panel.xml": &fstest.MapFile{Data: []byte(
			`<background>` +
				`<color value="@color/panel" />` +
				`<linearGradient from="0%,0%" to="100%,0%">` +
				`<stop offset="0%" color="#ffff0000" />` +
				`<stop offset="100%" color="#ff0000ff" />` +
				`</linearGradient>` +
				`<radialGradient center="50%,50%" radius="50%">` +
				`<stop offset="0" color="#ffffffff" />` +
				`<stop offset="1" color="#00000000" />` +
				`</radialGradient>` +
				`<angularGradient center="50%,50%" startAngle="45">` +
				`<stop offset="0" color="#ff00ff00" />` +
				`<stop offset="1" color="#ffff0000" />` +
				`</angularGradient>` +
				`</background>`,
		)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<View id="@+id/panel" background="@background/panel" />`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	view, ok := root.FindViewById[View]("panel")
	if !ok || len(view.backgroundLayers) != 4 {
		t.Fatalf("background layers = %#v", view.backgroundLayers)
	}
	for index, layer := range view.backgroundLayers {
		switch index {
		case 0:
			if layer.(ColorBackground).Color != Hex("#FF203040") {
				t.Fatalf("color layer = %#v", layer)
			}
		case 1:
			gradient := layer.(LinearGradientBackground)
			if !gradient.Relative || len(gradient.Gradient.Stops) != 2 {
				t.Fatalf("linear layer = %#v", gradient)
			}
		case 2:
			gradient := layer.(RadialGradientBackground)
			if !gradient.Relative || gradient.Radius != 0.5 {
				t.Fatalf("radial layer = %#v", gradient)
			}
		case 3:
			gradient := layer.(AngularGradientBackground)
			if !gradient.Relative || gradient.StartAngle != 45 {
				t.Fatalf("angular layer = %#v", gradient)
			}
		}
	}

	_, err = LoadResources(fstest.MapFS{
		"drawable/bad.xml": &fstest.MapFile{Data: []byte(
			`<background><linearGradient from="bad" /></background>`,
		)},
	})
	if err == nil || !strings.Contains(err.Error(), "gradient point") {
		t.Fatalf("invalid background resource error = %v", err)
	}
}

func TestDeclarativeSurfaceResourceAppliesCompleteAppearance(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"drawable/card.xml": &fstest.MapFile{Data: []byte(
			`<surface>` +
				`<color value="#ff101820" />` +
				`<corners topLeftX="16dp" topLeftY="8dp" ` +
				`topRightX="6dp" topRightY="6dp" ` +
				`bottomRightX="4dp" bottomRightY="4dp" ` +
				`bottomLeftX="2dp" bottomLeftY="2dp" />` +
				`<border width="1dp" color="#ff334455" ` +
				`leftWidth="3dp" leftColor="#ffff0000" dashed="true" ` +
				`dash="4dp" gap="2dp" position="outside" />` +
				`<shadow offsetX="2dp" offsetY="6dp" blur="12dp" ` +
				`spread="1dp" color="#66000000" />` +
				`<shadow offsetY="1dp" blur="3dp" inset="true" ` +
				`color="#33000000" />` +
				`</surface>`,
		)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<View id="@+id/card" surface="@surface/card" />`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	card, ok := root.FindViewById[View]("card")
	if !ok {
		t.Fatal("card was not inflated")
	}
	if len(card.backgroundLayers) != 1 || !card.cornerRadiiSet ||
		card.cornerRadii.TopLeftX != 16 || card.cornerRadii.BottomLeftY != 2 ||
		card.boxBorder == nil ||
		card.boxBorder.Edges.Widths.Left != 3 ||
		card.boxBorder.Edges.Widths.Top != 1 ||
		card.boxBorder.Edges.Colors.Left != RGB(255, 0, 0) ||
		card.boxBorder.Edges.Colors.Top != Hex("#FF334455") ||
		!card.boxBorder.Outside ||
		!card.boxBorder.Dashed || card.boxBorder.Dash != 4 || card.boxBorder.Gap != 2 ||
		len(card.shadows) != 2 || card.shadows[0].Blur != 12 ||
		!card.shadows[1].Inset {
		t.Fatalf("inflated surface is incomplete: %#v", card)
	}
	if card.boxBorder.Radii != card.cornerRadii {
		t.Fatalf("border radii = %+v, want %+v", card.boxBorder.Radii, card.cornerRadii)
	}

	if _, err := LoadResources(fstest.MapFS{
		"drawable/bad.xml": &fstest.MapFile{Data: []byte(
			`<surface><shadow blur="-1dp" /></surface>`,
		)},
	}); err == nil || !strings.Contains(err.Error(), "blur must be non-negative") {
		t.Fatalf("invalid surface shadow error = %v", err)
	}
}

func TestBackgroundImagePositionAndDottedBorder(t *testing.T) {
	image := NewImageFromRGBA(2, 1, []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
	})
	bounds := Rect{Right: 100, Bottom: 50}
	topLeft := backgroundImageRect(
		bounds, image, ImageScaleCenter, Point{X: 0, Y: 0},
	)
	bottomRight := backgroundImageRect(
		bounds, image, ImageScaleCenter, Point{X: 1, Y: 1},
	)
	if topLeft != (Rect{Right: 2, Bottom: 1}) ||
		bottomRight != (Rect{Left: 98, Top: 49, Right: 100, Bottom: 50}) {
		t.Fatalf("positioned images = topLeft:%+v bottomRight:%+v", topLeft, bottomRight)
	}

	color := RGB(20, 30, 40)
	canvas := paintSurfaceView(t, func(view *View) {
		view.SetBoxBorder(&BoxBorder{
			Edges: BorderEdges{
				Widths: Insets{Left: 2, Top: 2, Right: 2, Bottom: 2},
				Colors: BorderColors{
					Left: color, Top: color, Right: color, Bottom: color,
				},
			},
			LineStyle: BorderDotted,
			Dash:      2,
			Gap:       2,
		})
	})
	segments := 0
	for _, call := range canvas.calls {
		if call.op == "rect" && call.paint.Color == color {
			segments++
		}
	}
	if segments < 8 {
		t.Fatalf("dotted border segments = %d, want multiple segments per side", segments)
	}
}
