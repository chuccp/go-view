package view

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestScrollRegionClampsAxesAndTracksTwoAxisMetrics(t *testing.T) {
	region := NewScrollRegion()
	region.Update(Size{Width: 100, Height: 80}, Size{Width: 300, Height: 280})
	region.ScrollTo(50, 500)
	if got := region.Offset(); got != (Point{Y: 200}) {
		t.Fatalf("vertical-only offset = %+v, horizontal must remain zero", got)
	}

	region.SetAxes(ScrollAxisBoth)
	region.ScrollTo(120, 90)
	if got := region.Offset(); got != (Point{X: 120, Y: 90}) {
		t.Fatalf("two-axis offset = %+v", got)
	}
	region.Update(Size{Width: 250, Height: 200}, Size{Width: 300, Height: 280})
	if got := region.Offset(); got != (Point{X: 50, Y: 80}) {
		t.Fatalf("clamped two-axis offset = %+v", got)
	}
	region.Update(Size{Width: 250, Height: 200}, Size{Width: 600, Height: 500})
	if got := region.Offset(); got != (Point{X: 50, Y: 80}) {
		t.Fatalf("content growth changed visible offset to %+v", got)
	}
}

func TestScrollRegionUpdatePreservesSelectedVisibleAnchor(t *testing.T) {
	region := NewScrollRegion().SetAxes(ScrollAxisBoth)
	region.Update(
		Size{Width: 100, Height: 80},
		Size{Width: 300, Height: 300},
	)
	region.ScrollTo(80, 120)
	if !region.UpdatePreservingAnchor(
		Size{Width: 100, Height: 80},
		Size{Width: 360, Height: 420},
		Point{X: 230, Y: 350},
		Point{X: 50, Y: 30},
		ScrollAxisBoth,
	) {
		t.Fatal("anchored metrics update did not change the offset")
	}
	if got := region.Offset(); got != (Point{X: 180, Y: 320}) {
		t.Fatalf("anchored offset = %+v, want (180,320)", got)
	}
}

func TestScrollRegionWheelAndKeyboardUseConfiguredAxes(t *testing.T) {
	region := NewScrollRegion().
		SetAxes(ScrollAxisBoth).
		SetStep(20)
	region.Update(Size{Width: 100, Height: 50}, Size{Width: 500, Height: 500})

	if !region.HandleWheel(&Event{DeltaX: 2, DeltaY: 3}) {
		t.Fatal("two-axis wheel was not consumed")
	}
	if got := region.Offset(); got != (Point{X: 40, Y: 60}) {
		t.Fatalf("wheel offset = %+v", got)
	}
	if !region.HandleKey(&Event{Key: KeyRight}) ||
		!region.HandleKey(&Event{Key: KeyPageDown}) {
		t.Fatal("keyboard movement was not consumed")
	}
	got := region.Offset()
	if got.X != 60 || got.Y != 100 {
		t.Fatalf("keyboard offset = %+v, want (60,100)", got)
	}
	region.HandleKey(&Event{Key: KeyHome})
	if got := region.Offset(); got != (Point{X: 60}) {
		t.Fatalf("Home offset = %+v", got)
	}
	region.HandleKey(&Event{Key: KeyEnd})
	if got := region.Offset(); got != (Point{X: 60, Y: 450}) {
		t.Fatalf("End offset = %+v", got)
	}
}

func TestScrollRegionSnapPointsAndFlingSettle(t *testing.T) {
	region := NewScrollRegion().
		SetAxes(ScrollAxisBoth).
		SetPhysics(ScrollPhysics{
			Inertia:        true,
			Deceleration:   5,
			SettleDuration: 100 * time.Millisecond,
			SnapPointsX:    []float32{40, 100},
			SnapPointsY:    []float32{120, 240},
		})
	region.Update(Size{Width: 100, Height: 100}, Size{Width: 300, Height: 400})
	region.ScrollTo(42, 225)
	if !region.Snap() {
		t.Fatal("nearby snap points were not selected")
	}
	if got := region.Offset(); got != (Point{X: 40, Y: 240}) {
		t.Fatalf("snapped offset = %+v", got)
	}

	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	region.ScrollTo(0, 0)
	if !region.Fling(target, 500, 0) {
		t.Fatal("fling did not start")
	}
	host.RunFrame()
	clock.Advance(40 * time.Millisecond)
	host.RunFrame()
	if got := region.Offset().X; got <= 0 || got >= 100 {
		t.Fatalf("mid-fling offset = %v, want between 0 and 100", got)
	}
	clock.Advance(150 * time.Millisecond)
	host.RunFrame()
	if got := region.Offset().X; got != 100 {
		t.Fatalf("settled fling offset = %v, want 100", got)
	}
}

func TestScrollViewScrollsBothAxesAndDrawsBothScrollbars(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 80, nil)
	scroll := NewScrollView(ctx).SetScrollAxes(ScrollAxisBoth)
	content := NewView(ctx)
	content.SetSize(300, 220)
	scroll.AddView(content)
	host.SetContentView(scroll)
	host.Paint(&fakeCanvas{})

	host.MouseWheel(50, 40, 1, 1)
	if got := scroll.ScrollX(); got != 48 {
		t.Fatalf("scrollX = %v, want 48", got)
	}
	if got := scroll.ScrollY(); got != 48 {
		t.Fatalf("scrollY = %v, want 48", got)
	}
	host.Paint(&fakeCanvas{})
	if content.bounds.Left != -48 || content.bounds.Top != -48 {
		t.Fatalf("content bounds = %+v, want (-48,-48)", content.bounds)
	}

	canvas := &fakeCanvas{}
	scroll.DrawOverlay(scroll.View, canvas, Rect{Right: 100, Bottom: 80})
	rounds := 0
	for _, call := range canvas.calls {
		if call.op == "round" {
			rounds++
		}
	}
	if rounds != 4 {
		t.Fatalf("two-axis scrollbar draw calls = %d, want 4", rounds)
	}
}

func TestScrollViewPreservesVisibleAnchorWhenContentGrows(t *testing.T) {
	ctx := &testContext{}
	scroll := NewScrollView(ctx)
	viewport := Size{Width: 100, Height: 80}
	scroll.updateScrollMetrics(viewport, Size{Width: 100, Height: 300})
	scroll.ScrollToPosition(0, scroll.MaxScrollY())
	if got := scroll.ScrollY(); got != 220 {
		t.Fatalf("initial bottom offset = %v, want 220", got)
	}

	scroll.updateScrollMetrics(viewport, Size{Width: 100, Height: 360})
	if got := scroll.ScrollY(); got != 220 {
		t.Fatalf("visible anchor moved to %v, want 220", got)
	}
	metrics := scroll.ScrollMetrics()
	if got := 300 - metrics.Offset.Y; got != 80 {
		t.Fatalf("new content changed old bottom anchor position to %v", got)
	}

	scroll.ScrollToPosition(0, 90)
	scroll.updateScrollMetrics(viewport, Size{Width: 100, Height: 420})
	if got := scroll.ScrollY(); got != 90 {
		t.Fatalf("non-edge growth moved visible anchor to %v", got)
	}
}

func TestScrollViewPanCanBeEnabledAndDoesNotChangeSize(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 80, nil)
	scroll := NewScrollView(ctx).
		SetScrollAxes(ScrollAxisBoth).
		SetPanEnabled(true)
	content := NewView(ctx)
	content.SetSize(300, 220)
	scroll.AddView(content)
	host.SetContentView(scroll)
	host.Paint(&fakeCanvas{})

	down := &Event{
		Type: EventMouseDown, Button: MouseLeft,
		ClientX: 70, ClientY: 60, OffsetX: 70, OffsetY: 60,
	}
	scroll.HandleMouseDown(scroll.View, down)
	if !down.DefaultPrevented() {
		t.Fatal("pan start did not reserve the pointer")
	}
	scroll.HandleMouseMove(scroll.View, &Event{
		Type: EventMouseMove, Button: MouseLeft,
		ClientX: 40, ClientY: 30, OffsetX: 40, OffsetY: 30,
	})
	if got := scroll.ScrollMetrics().Offset; got != (Point{X: 30, Y: 30}) {
		t.Fatalf("panned offset = %+v", got)
	}
	scroll.HandleMouseUp(scroll.View, &Event{
		Type: EventMouseUp, Button: MouseLeft,
		ClientX: 40, ClientY: 30,
	})
	if got := content.measuredW; got != 300 {
		t.Fatalf("panning changed content size from 300 to %v", got)
	}
}

func TestScrollViewKeyboardAndStatePersistBothAxes(t *testing.T) {
	ctx := &testContext{}
	scroll := NewScrollView(ctx).SetScrollAxes(ScrollAxisBoth)
	content := NewView(ctx)
	content.SetSize(300, 400)
	scroll.AddView(content)
	scroll.region.Update(
		Size{Width: 100, Height: 100},
		Size{Width: 300, Height: 400},
	)
	scroll.ScrollToPosition(120, 150)

	state := newTestState()
	scroll.SaveViewState(scroll.View, state)
	scroll.ScrollToPosition(0, 0)
	scroll.RestoreViewState(scroll.View, state)
	if got := scroll.ScrollMetrics().Offset; got != (Point{X: 120, Y: 150}) {
		t.Fatalf("restored offset = %+v", got)
	}
	event := &Event{Type: EventKeyDown, Key: KeyPageDown}
	scroll.HandleKeyDown(scroll.View, event)
	if !event.DefaultPrevented() || scroll.ScrollY() <= 150 {
		t.Fatalf("keyboard scroll did not advance: offset=%+v prevented=%v",
			scroll.ScrollMetrics().Offset, event.DefaultPrevented())
	}
}

func TestScrollViewAttributesAndStyleShareRegionConfiguration(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": &fstest.MapFile{Data: []byte(`<resources>
			<attr name="scrollAxes" format="string" />
			<attr name="scrollStep" format="dimension" />
			<attr name="scrollPan" format="boolean" />
			<attr name="scrollInertia" format="boolean" />
			<attr name="scrollDeceleration" format="float" />
			<attr name="scrollFlingMin" format="dimension" />
			<attr name="scrollFlingMax" format="dimension" />
			<attr name="scrollSettle" format="string" />
			<attr name="scrollSnapInterval" format="dimension" />
			<attr name="scrollSnapX" format="string" />
			<attr name="scrollSnapY" format="string" />
		</resources>`)},
		"values/styles.xml": &fstest.MapFile{Data: []byte(`<resources>
			<style name="Widget.TwoAxisScroll">
				<item name="scrollAxes">both</item>
				<item name="scrollStep">32dp</item>
				<item name="scrollPan">true</item>
				<item name="scrollInertia">true</item>
				<item name="scrollDeceleration">7</item>
				<item name="scrollFlingMin">100dp</item>
				<item name="scrollFlingMax">5000dp</item>
				<item name="scrollSettle">500ms</item>
				<item name="scrollSnapInterval">80dp</item>
				<item name="scrollSnapX">0dp;120dp</item>
				<item name="scrollSnapY">40dp;240dp</item>
			</style>
		</resources>`)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<ScrollView style="@style/Widget.TwoAxisScroll"><View /></ScrollView>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	scroll := root.content.(*ScrollView)
	if scroll.region.Axes() != ScrollAxisBoth || scroll.region.step != 32 || !scroll.panEnabled {
		t.Fatalf("scroll configuration = axes:%v step:%v pan:%v",
			scroll.region.Axes(), scroll.region.step, scroll.panEnabled)
	}
	physics := scroll.region.Physics()
	if !physics.Inertia || physics.Deceleration != 7 ||
		physics.MinFlingVelocity != 100 || physics.MaxFlingVelocity != 5000 ||
		physics.SettleDuration != 500*time.Millisecond ||
		physics.SnapInterval != 80 ||
		len(physics.SnapPointsX) != 2 || physics.SnapPointsX[1] != 120 ||
		len(physics.SnapPointsY) != 2 || physics.SnapPointsY[1] != 240 {
		t.Fatalf("scroll physics = %+v", physics)
	}
	tree := TreeXML(root)
	for _, want := range []string{
		`scrollAxes="both"`,
		`scrollStep="32dp"`,
		`scrollPan="true"`,
		`scrollInertia="true"`,
		`scrollSnapX="0dp;120dp"`,
	} {
		if !strings.Contains(tree, want) {
			t.Fatalf("TreeXML omitted %q:\n%s", want, tree)
		}
	}
}

func TestScrollViewOrientationShorthandSelectsOneAxis(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<ScrollView orientation="horizontal"><View /></ScrollView>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	if axes := root.content.(*ScrollView).region.Axes(); axes != ScrollAxisHorizontal {
		t.Fatalf("orientation axes = %v, want horizontal", axes)
	}
}

func TestScrollViewChainsNestedScrollRemainder(t *testing.T) {
	ctx := &testContext{}
	outer := NewScrollView(ctx)
	inner := NewScrollView(ctx)
	outer.AddView(inner)
	outer.region.Update(Size{Width: 100, Height: 100}, Size{Height: 500})
	inner.region.Update(Size{Width: 100, Height: 100}, Size{Height: 300})
	inner.ScrollTo(200)

	remainingX, remainingY := inner.DispatchNestedScroll(0, 0, 0, 60)
	if remainingX != 0 || remainingY != 0 {
		t.Fatalf("nested remainder = (%v,%v), want consumed by outer", remainingX, remainingY)
	}
	if inner.ScrollY() != 200 || outer.ScrollY() != 60 {
		t.Fatalf("nested offsets inner=%v outer=%v", inner.ScrollY(), outer.ScrollY())
	}
}
