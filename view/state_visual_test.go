package view

import (
	"testing"
	"time"
)

func TestStateStyleExtendsFullVisualSurface(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 240, 180, nil)
	root := NewFrameLayout(ctx)
	v := NewView(ctx)
	v.SetSize(100, 40)

	normalPadding := Insets{Left: 10, Top: 5, Right: 12, Bottom: 6}
	hoverPadding := Insets{Left: 16, Top: 8, Right: 16, Bottom: 8}
	set := &StateStyleSet{
		Normal: SurfaceStyle{
			Fill:             RGB(10, 20, 30),
			BackgroundLayers: []BackgroundLayer{ColorBackground{Color: RGBA(10, 20, 30, 1)}},
			BoxBorder: &BoxBorder{
				Edges: BorderEdges{
					Widths: Insets{Left: 2, Top: 1, Right: 3, Bottom: 1},
					Colors: BorderColors{Left: RGB(200, 0, 0)},
				},
				Radii: UniformCornerRadii(6),
			},
			Shadows:         []Shadow{{OffsetY: 4, Blur: 8, Color: RGBA(0, 0, 0, 0.2)}},
			ContentFilters:  []Filter{{Blur: 2}},
			BackdropFilters: []Filter{{Saturation: 0.1}},
			Transform: &StateTransform{
				TranslationX: 5,
				ScaleX:       1.2,
				Alpha:        0.8,
				SetAlpha:     true,
			},
			Layout: &StateLayout{
				Width:   DIP(80),
				Padding: &normalPadding,
			},
		},
		Hover: SurfaceStyle{
			Fill:             RGB(80, 90, 100),
			BackgroundLayers: []BackgroundLayer{ColorBackground{Color: RGBA(80, 90, 100, 1)}},
			BoxBorder: &BoxBorder{
				Edges: BorderEdges{
					Widths: Insets{Left: 4, Top: 2, Right: 5, Bottom: 2},
					Colors: BorderColors{Left: RGB(0, 0, 255)},
				},
				Radii: UniformCornerRadii(12),
			},
			Shadows:         []Shadow{{OffsetY: 10, Blur: 14, Color: RGBA(0, 0, 0, 0.4)}},
			ContentFilters:  []Filter{{Blur: 6}},
			BackdropFilters: []Filter{{Saturation: 0.4}},
			Transform: &StateTransform{
				TranslationX: 15,
				ScaleX:       1.4,
				Alpha:        0.5,
				SetAlpha:     true,
			},
			Layout: &StateLayout{
				Width:   DIP(120),
				Padding: &hoverPadding,
			},
		},
	}
	v.SetStateStyle(set)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if v.padding != normalPadding {
		t.Fatalf("normal padding = %+v, want %+v", v.padding, normalPadding)
	}
	if v.lp.Width != WrapContent || v.lp.WidthLength != DIP(80) {
		t.Fatalf("normal layout width = %v/%+v", v.lp.Width, v.lp.WidthLength)
	}
	layers := v.resolvedBackgroundLayers()
	if len(layers) != 1 || layers[0].(ColorBackground).Color != RGBA(10, 20, 30, 1) {
		t.Fatalf("normal resolved layers = %#v", layers)
	}
	border := v.resolvedBoxBorder()
	if border == nil || border.Edges.Widths.Left != 2 || border.Edges.Colors.Left != RGB(200, 0, 0) {
		t.Fatalf("normal resolved border = %#v", border)
	}
	if shadows := v.resolvedShadows(); len(shadows) != 1 || shadows[0].Blur != 8 {
		t.Fatalf("normal resolved shadows = %#v", shadows)
	}
	if filters := v.resolvedContentFilters(); len(filters) != 1 || filters[0].Blur != 2 {
		t.Fatalf("normal resolved filters = %#v", filters)
	}
	if filters := v.resolvedBackdropFilters(); len(filters) != 1 || filters[0].Saturation != 0.1 {
		t.Fatalf("normal resolved backdrop = %#v", filters)
	}
	transform := v.effectiveTransform()
	if transform.TranslationX != 5 || transform.ScaleX != 1.2 || transform.Alpha != 0.8 {
		t.Fatalf("normal effective transform = %+v", transform)
	}
	scene := host.LastFrameScene()
	if required := scene.RequiredCapabilities(); !required.ContentFilters || !required.BackdropFilters {
		t.Fatalf("scene required capabilities = %+v", required)
	}

	v.hovered = true
	v.refreshVisualState(false)
	host.Paint(&fakeCanvas{})
	if v.padding != hoverPadding {
		t.Fatalf("hover padding = %+v, want %+v", v.padding, hoverPadding)
	}
	if v.lp.WidthLength != DIP(120) {
		t.Fatalf("hover layout width = %+v", v.lp.WidthLength)
	}
	if got := v.resolvedBackgroundLayers()[0].(ColorBackground).Color; got != RGBA(80, 90, 100, 1) {
		t.Fatalf("hover background layer = %v", got)
	}
	if got := v.resolvedBoxBorder(); got == nil || got.Edges.Widths.Left != 4 || got.Radii.TopLeftX != 12 {
		t.Fatalf("hover box border = %#v", got)
	}
	if got := v.resolvedShadows(); len(got) != 1 || got[0].OffsetY != 10 || got[0].Color != RGBA(0, 0, 0, 0.4) {
		t.Fatalf("hover shadows = %#v", got)
	}
	if got := v.resolvedContentFilters(); len(got) != 1 || got[0].Blur != 6 {
		t.Fatalf("hover filters = %#v", got)
	}
	if got := v.resolvedBackdropFilters(); len(got) != 1 || got[0].Saturation != 0.4 {
		t.Fatalf("hover backdrop = %#v", got)
	}
	transform = v.effectiveTransform()
	if transform.TranslationX != 15 || transform.ScaleX != 1.4 || transform.Alpha != 0.5 {
		t.Fatalf("hover effective transform = %+v", transform)
	}

	v.ClearStateStyle()
	if v.padding != (Insets{}) {
		t.Fatalf("cleared padding = %+v, want base zero", v.padding)
	}
	if v.lp.Width != 100 || v.lp.WidthLength.isSet() {
		t.Fatalf("cleared layout = %v/%+v, want base 100", v.lp.Width, v.lp.WidthLength)
	}
	if got := v.effectiveTransform(); got.TranslationX != 0 || got.ScaleX != 1 {
		t.Fatalf("cleared effective transform = %+v", got)
	}
}

func TestStateStyleInterpolatesExtendedVisualSurface(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 240, 180, nil)
	root := NewFrameLayout(ctx)
	v := NewView(ctx)
	v.SetSize(100, 40)
	normalPadding := Insets{Left: 4, Right: 4}
	hoverPadding := Insets{Left: 12, Right: 12}
	set := &StateStyleSet{
		Transition: 100 * time.Millisecond,
		Normal: SurfaceStyle{
			Fill:             RGB(0, 0, 0),
			BackgroundLayers: []BackgroundLayer{ColorBackground{Color: RGBA(0, 0, 0, 1)}},
			BoxBorder: &BoxBorder{
				Edges: BorderEdges{Widths: Insets{Left: 1, Top: 1, Right: 1, Bottom: 1}},
				Radii: UniformCornerRadii(4),
			},
			Shadows:         []Shadow{{OffsetY: 2, Blur: 4}},
			ContentFilters:  []Filter{{Blur: 2}},
			BackdropFilters: []Filter{{Saturation: 0.1}},
			Transform:       &StateTransform{TranslationX: 0, ScaleX: 1},
			Layout:          &StateLayout{Padding: &normalPadding},
		},
		Hover: SurfaceStyle{
			Fill:             RGB(100, 100, 100),
			BackgroundLayers: []BackgroundLayer{ColorBackground{Color: RGBA(100, 100, 100, 1)}},
			BoxBorder: &BoxBorder{
				Edges: BorderEdges{Widths: Insets{Left: 5, Top: 5, Right: 5, Bottom: 5}},
				Radii: UniformCornerRadii(12),
			},
			Shadows:         []Shadow{{OffsetY: 10, Blur: 20}},
			ContentFilters:  []Filter{{Blur: 10}},
			BackdropFilters: []Filter{{Saturation: 0.5}},
			Transform:       &StateTransform{TranslationX: 20, ScaleX: 1.4},
			Layout:          &StateLayout{Padding: &hoverPadding},
		},
	}
	v.SetStateStyle(set)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)

	v.hovered = true
	v.refreshVisualState(true)
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()

	cached, _ := v.cachedDrawStyle()
	if cached.fill == RGB(0, 0, 0) || cached.fill == RGB(100, 100, 100) {
		t.Fatalf("mid-transition fill = %v, want interpolated", cached.fill)
	}
	layer := v.resolvedBackgroundLayers()[0].(ColorBackground).Color
	if layer.R == 0 || layer.R == 100 {
		t.Fatalf("mid-transition background layer = %v", layer)
	}
	border := v.resolvedBoxBorder()
	if border == nil || border.Edges.Widths.Left <= 1 || border.Edges.Widths.Left >= 5 {
		t.Fatalf("mid-transition border width = %#v", border)
	}
	if shadows := v.resolvedShadows(); len(shadows) != 1 || shadows[0].OffsetY <= 2 || shadows[0].OffsetY >= 10 {
		t.Fatalf("mid-transition shadow = %#v", shadows)
	}
	if filters := v.resolvedContentFilters(); len(filters) != 1 || filters[0].Blur <= 2 || filters[0].Blur >= 10 {
		t.Fatalf("mid-transition filter = %#v", filters)
	}
	if filters := v.resolvedBackdropFilters(); len(filters) != 1 ||
		filters[0].Saturation <= 0.1 || filters[0].Saturation >= 0.5 {
		t.Fatalf("mid-transition backdrop = %#v", filters)
	}
	if transform := v.effectiveTransform(); transform.TranslationX <= 0 || transform.TranslationX >= 20 {
		t.Fatalf("mid-transition transform = %+v", transform)
	}
	if v.padding.Left <= 4 || v.padding.Left >= 12 {
		t.Fatalf("mid-transition padding = %+v", v.padding)
	}

	clock.Advance(time.Second)
	host.RunFrame()
	if got := v.resolvedContentFilters()[0].Blur; got != 10 {
		t.Fatalf("final filter blur = %v, want 10", got)
	}
	if got := v.padding.Left; got != 12 {
		t.Fatalf("final padding left = %v, want 12", got)
	}
	if host.NeedsFrame() {
		t.Fatal("completed state transition still requests frames")
	}
}

func TestStateStyleNilOverridesInheritRegularSurface(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewFrameLayout(ctx)
	v := NewView(ctx)
	v.SetSize(60, 30)
	v.SetBackgroundLayers(ColorBackground{Color: RGB(1, 2, 3)})
	v.SetBoxBorder(&BoxBorder{
		Edges: BorderEdges{Widths: Insets{Left: 2}},
		Radii: UniformCornerRadii(4),
	})
	v.SetShadows(Shadow{OffsetY: 3, Blur: 6})
	v.SetFilters(Filter{Blur: 3})
	v.SetBackdropFilters(Filter{Saturation: 0.2})
	v.SetStateStyle(&StateStyleSet{
		Normal: SurfaceStyle{Fill: RGB(9, 9, 9), Radius: 4},
	})
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if got := v.resolvedBackgroundLayers(); len(got) != 1 || got[0].(ColorBackground).Color != RGB(1, 2, 3) {
		t.Fatalf("inherited layers = %#v", got)
	}
	if got := v.resolvedBoxBorder(); got == nil || got.Edges.Widths.Left != 2 {
		t.Fatalf("inherited border = %#v", got)
	}
	if got := v.resolvedShadows(); len(got) != 1 || got[0].Blur != 6 {
		t.Fatalf("inherited shadows = %#v", got)
	}
	if got := v.resolvedContentFilters(); len(got) != 1 || got[0].Blur != 3 {
		t.Fatalf("inherited filters = %#v", got)
	}
	if got := v.resolvedBackdropFilters(); len(got) != 1 || got[0].Saturation != 0.2 {
		t.Fatalf("inherited backdrop = %#v", got)
	}
	if got := v.effectiveTransform(); got.TranslationX != 0 || got.Alpha != 1 {
		t.Fatalf("inherited transform = %+v", got)
	}
}

func TestRoundedClipControlsChildHitAndSceneReplay(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 160, 120, nil)
	root := NewFrameLayout(ctx)
	root.SetSize(100, 100)
	root.SetClipRadius(20)
	child := NewButton(ctx, "child")
	child.SetSize(100, 100)
	root.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if hit := root.View.HitTestPoint(2, 2); hit != nil {
		t.Fatalf("corner point hit %p, want nil", hit)
	}
	if hit := root.View.HitTestPoint(50, 50); hit != child.View {
		t.Fatalf("center hit = %p, want child %p", hit, child.View)
	}

	host.Paint(&fakeCanvas{})
	scene := host.LastFrameScene()
	scene.Partial = false
	recorder := &fakeCanvas{}
	scene.Replay(recorder)
	found := false
	for _, call := range recorder.calls {
		if call.op == "clip-round-round" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("scene replay did not apply rounded clip: %#v", recorder.calls)
	}

	root.SetClipRadii(CornerRadii{
		TopLeftX: 30, TopLeftY: 30,
		BottomRightX: 10, BottomRightY: 10,
	})
	if radius := root.ClipRadius(); radius != 0 {
		t.Fatalf("non-uniform ClipRadius = %v, want 0", radius)
	}
	if radii := root.ClipRadii(); radii.TopLeftX != 30 || radii.BottomRightX != 10 {
		t.Fatalf("ClipRadii = %+v", radii)
	}
	root.SetClipRadius(0)
	host.Paint(&fakeCanvas{})
	if hit := root.View.HitTestPoint(2, 2); hit == nil {
		t.Fatal("cleared rounded clip still rejects corner hit")
	}
}
