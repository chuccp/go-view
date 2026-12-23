package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestIndependentPositionDoesNotOccupyParentLayout(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 300, nil)
	root := NewLinearLayout(ctx, Vertical)
	first := fixedMeasureView(ctx, 100, 20)
	independent := fixedMeasureView(ctx, 80, 30)
	independent.SetPositionMode(PositionIndependent)
	independent.SetPositionOffsets(DIP(10), DIP(12), Length{}, Length{})
	last := fixedMeasureView(ctx, 100, 20)
	root.AddView(first)
	root.AddView(independent)
	root.AddView(last)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if got := first.BoundsInWindow(); got.Top != 0 || got.Bottom != 20 {
		t.Fatalf("first flow child = %+v, want y=0..20", got)
	}
	if got := last.BoundsInWindow(); got.Top != 20 || got.Bottom != 40 {
		t.Fatalf("flow child moved for independent sibling: %+v", got)
	}
	if got := independent.BoundsInWindow(); got != (Rect{Left: 10, Top: 12, Right: 90, Bottom: 42}) {
		t.Fatalf("independent child = %+v, want (10,12)-(90,42)", got)
	}
}

func TestOppositeOffsetsDerivePositionedSize(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 200, nil)
	root := NewFrameLayout(ctx)
	child := fixedMeasureView(ctx, 25, 15)
	child.SetPositionMode(PositionIndependent)
	child.SetPositionOffsets(DIP(10), DIP(20), DIP(30), DIP(40))
	root.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if child.GetWidth() != 360 || child.GetHeight() != 140 {
		t.Fatalf("derived size = %vx%v, want 360x140", child.GetWidth(), child.GetHeight())
	}
	if got := child.BoundsInWindow(); got != (Rect{Left: 10, Top: 20, Right: 370, Bottom: 160}) {
		t.Fatalf("positioned bounds = %+v, want (10,20)-(370,160)", got)
	}
}

func TestIndependentPositionUsesNearestPositionArea(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 300, nil)
	root := NewFrameLayout(ctx)
	area := NewFrameLayout(ctx)
	area.SetSize(200, 150)
	root.AddView(area.View, LayoutParams{
		Width:   200,
		Height:  150,
		Margins: Insets{Left: 50, Top: 40},
	})
	area.SetPositionArea(true)
	child := fixedMeasureView(ctx, 30, 20)
	child.SetPositionMode(PositionIndependent)
	child.SetPositionOffsets(DIP(10), DIP(12), Length{}, Length{})
	area.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if got := area.BoundsInWindow(); got.Left != 50 || got.Top != 40 {
		t.Fatalf("position area bounds = %+v, want origin (50,40)", got)
	}
	if got := child.BoundsInWindow(); got != (Rect{Left: 60, Top: 52, Right: 90, Bottom: 72}) {
		t.Fatalf("child bounds = %+v, want (60,52)-(90,72)", got)
	}
}

func TestWindowPositionIgnoresNormalAncestorFlow(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 200, nil)
	root := NewFrameLayout(ctx)
	normal := NewFrameLayout(ctx)
	normal.SetSize(100, 80)
	root.AddView(normal.View, LayoutParams{
		Width: 100, Height: 80, Margins: Insets{Left: 90, Top: 70},
	})
	window := fixedMeasureView(ctx, 50, 30)
	window.SetPositionMode(PositionWindow)
	window.SetPositionOffsets(Length{}, Length{}, DIP(20), DIP(10))
	normal.AddView(window)
	normal.SetTranslation(25, 15)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if got := window.BoundsInWindow(); got != (Rect{Left: 330, Top: 160, Right: 380, Bottom: 190}) {
		t.Fatalf("window-positioned bounds = %+v, want (330,160)-(380,190)", got)
	}
	if hit := root.View.HitTestPoint(350, 170); hit != window {
		t.Fatalf("window-positioned hit = %v, want promoted child", hit)
	}
}

func TestLayerOrderChangesPointerOrderWithoutTreeOrder(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	root := NewFrameLayout(ctx)
	low := NewButton(ctx, "low")
	low.SetSize(100, 80)
	high := NewButton(ctx, "high")
	high.SetSize(100, 80)
	high.SetLayerOrder(5)
	root.AddView(low)
	root.AddView(high)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	if focusables := host.root.focusables(); len(focusables) != 2 ||
		focusables[0] != low.View || focusables[1] != high.View {
		t.Fatalf("focusable layer order = %v, want low then high", focusables)
	}
	if hit := root.View.HitTestPoint(20, 20); hit != high.View {
		t.Fatalf("hit = %v, want high-layer View", hit)
	}
	high.SetLayerOrder(-5)
	host.Paint(&fakeCanvas{})
	if focusables := host.root.focusables(); len(focusables) != 2 || focusables[0] != high.View {
		t.Fatalf("first focusable after order change = %v, want high View", focusables)
	}
	if hit := root.View.HitTestPoint(20, 20); hit != low.View {
		t.Fatalf("hit after order change = %v, want low View", hit)
	}
}

func TestArrangementOrderChangesFlexPlacementOnly(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	flex := NewFlexLayout(ctx).SetDirection(FlexRow)
	first := fixedMeasureView(ctx, 50, 20)
	first.SetArrangementOrder(2)
	second := fixedMeasureView(ctx, 50, 20)
	second.SetArrangementOrder(1)
	flex.AddView(first)
	flex.AddView(second)
	host.SetContentView(flex)
	host.Paint(&fakeCanvas{})

	if first.BoundsInWindow().Left != 50 || second.BoundsInWindow().Left != 0 {
		t.Fatalf("arranged bounds: first=%+v second=%+v", first.BoundsInWindow(), second.BoundsInWindow())
	}
}

func TestScrollClampedPositionStaysInViewport(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 200, nil)
	scroll := NewScrollView(ctx).SetScrollAxes(ScrollAxisBoth)
	content := NewFrameLayout(ctx)
	content.SetSize(500, 500)
	clamped := fixedMeasureView(ctx, 50, 30)
	clamped.SetPositionMode(PositionScrollClamped)
	clamped.SetPositionOffsets(DIP(10), DIP(20), Length{}, Length{})
	content.AddView(clamped)
	scroll.AddView(content)
	host.SetContentView(scroll)
	host.Paint(&fakeCanvas{})

	if got := clamped.BoundsInWindow(); got.Top != 20 {
		t.Fatalf("initial clamped top = %v, want 20", got.Top)
	}
	scroll.ScrollToPosition(100, 100)
	host.Paint(&fakeCanvas{})
	if got := clamped.BoundsInWindow(); got.Top != 0 || got.Left != 0 {
		t.Fatalf("clamped bounds after scroll = %+v, want top=0 left=0", got)
	}
}

func TestXMLParsesPositioningAndOrder(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout>` +
				`<View id="@+id/box" layout_position="independent" layout_left="10dp" ` +
				`layout_top="20%" layout_layer="4" layout_order="-2" layout_positionArea="true" />` +
				`</FrameLayout>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	child, ok := root.FindViewById[View]("box")
	if !ok {
		t.Fatal("box was not inflated")
	}
	if child.lp.Position != PositionIndependent ||
		child.lp.PositionOffsets.Left != DIP(10) ||
		child.lp.PositionOffsets.Top != Percent(20) ||
		child.lp.LayerOrder != 4 ||
		child.lp.ArrangementOrder != -2 ||
		!child.lp.PositionArea {
		t.Fatalf("inflated positioning = %+v", child.lp)
	}
	xml := TreeXML(child)
	for _, want := range []string{
		`layout_position="independent"`,
		`layout_left="10dp"`,
		`layout_top="20%"`,
		`layout_layer="4"`,
		`layout_order="-2"`,
		`layout_positionArea="true"`,
	} {
		if !strings.Contains(xml, want) {
			t.Fatalf("TreeXML missing %q:\n%s", want, xml)
		}
	}
}
