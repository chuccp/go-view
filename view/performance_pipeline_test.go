package view

import (
	"fmt"
	"testing"
)

type countingMeasureCanvas struct {
	*fakeCanvas
	measures int
}

type countingMeasurer struct {
	measures int
	width    float32
	height   float32
}

func (m *countingMeasurer) MeasureContent(
	_ *View,
	_ Canvas,
	_, _ MeasureSpec,
) Size {
	m.measures++
	return Size{Width: m.width, Height: m.height}
}

func (c *countingMeasureCanvas) MeasureText(text string, paint Paint) Size {
	c.measures++
	return c.fakeCanvas.MeasureText(text, paint)
}

func TestPropertyChangeReusesLocalCommands(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	canvas.partial = true
	parent := NewFrameLayout(ctx)
	drawable := &countingDrawable{width: 60}
	child := NewCustomView(ctx, drawable)
	child.SetSize(60, 20)
	parent.AddView(child)
	root.SetContent(parent)
	host := &ViewHost{root: root}

	host.Paint(canvas)
	child.SetTranslation(24, 8)
	host.Paint(canvas)

	if drawable.draws != 1 {
		t.Fatalf("property change re-recorded local commands: draws=%d", drawable.draws)
	}
	telemetry := host.LastFrameTelemetry()
	if telemetry.LayoutCount != 0 || telemetry.RecordedNodes != 0 {
		t.Fatalf("property frame telemetry = %+v", telemetry)
	}
}

func TestLayoutUsesPartialDamage(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	canvas.partial = true
	column := NewLinearLayout(ctx, Vertical)
	first := NewView(ctx)
	first.SetSize(40, 20)
	second := NewView(ctx)
	second.SetSize(40, 20)
	column.AddView(first)
	column.AddView(second)
	root.SetContent(column)
	host := &ViewHost{root: root}

	host.Paint(canvas)
	first.SetWidth(120)
	host.Paint(canvas)

	telemetry := host.LastFrameTelemetry()
	if telemetry.LayoutCount != 1 {
		t.Fatalf("layout count = %d, want 1", telemetry.LayoutCount)
	}
	if telemetry.FullRedraw || telemetry.DamageRatio >= 1 {
		t.Fatalf("layout damage = %+v", telemetry)
	}
}

func TestFrameTelemetryCountsRecordedAndReusedNodes(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	canvas.partial = true
	parent := NewFrameLayout(ctx)
	first := NewCustomView(ctx, &countingDrawable{width: 60})
	first.SetSize(60, 20)
	second := NewCustomView(ctx, &countingDrawable{width: 40})
	second.SetSize(40, 20)
	parent.AddView(first)
	parent.AddView(second)
	root.SetContent(parent)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	host.SetFrameDeadline(0)
	first.Invalidate()
	host.Paint(canvas)
	telemetry := host.LastFrameTelemetry()
	if telemetry.RecordedNodes != 1 {
		t.Fatalf("recorded nodes = %d, want 1 (%+v)", telemetry.RecordedNodes, telemetry)
	}
	if telemetry.ReusedNodes == 0 {
		t.Fatalf("clean nodes were not counted as reused: %+v", telemetry)
	}
	if telemetry.SceneNodes < 3 || telemetry.SceneCommands == 0 {
		t.Fatalf("scene counters = %+v", telemetry)
	}
}

func TestSceneCacheBudgetAndClear(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	column := NewLinearLayout(ctx, Vertical)
	first := NewTextView(ctx, "first scene")
	second := NewTextView(ctx, "second scene")
	column.AddView(first)
	column.AddView(second)
	root.SetContent(column)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	stats := host.SceneCacheStats()
	if stats.Nodes < 3 || stats.Bytes == 0 || stats.Commands == 0 {
		t.Fatalf("scene cache stats = %+v", stats)
	}
	host.SetSceneCacheBudget(stats.Bytes - 1)
	reduced := host.SceneCacheStats()
	if reduced.Bytes >= stats.Bytes {
		t.Fatalf("scene budget did not evict: before=%+v after=%+v", stats, reduced)
	}
	host.ClearSceneCaches()
	if got := host.SceneCacheStats(); got.Nodes != 0 || got.Bytes != 0 {
		t.Fatalf("scene cache after clear = %+v", got)
	}
	scene := host.LastFrameScene()
	replay := &fakeCanvas{}
	scene.Replay(replay)
	if len(replay.calls) == 0 {
		t.Fatal("published scene was cleared with reusable cache entries")
	}
}

func TestTextMeasureCacheReusesShapingResult(t *testing.T) {
	ctx := &testContext{}
	canvas := &countingMeasureCanvas{fakeCanvas: &fakeCanvas{}}
	root := newViewRoot(ctx, canvas, 200, 100)
	text := NewTextView(ctx, "first text")
	root.SetContent(text)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	text.SetText("second text")
	host.Paint(canvas)
	text.SetText("first text")
	host.Paint(canvas)

	stats := host.TextMeasureCacheStats()
	if stats.Misses == 0 || stats.Hits == 0 {
		t.Fatalf("text measure cache = %+v", stats)
	}
	if canvas.measures != int(stats.Misses) {
		t.Fatalf("canvas measures = %d, misses = %d", canvas.measures, stats.Misses)
	}
}

func TestRelayoutBoundaryLimitsRemeasure(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	column := NewLinearLayout(ctx, Vertical)
	outsideMeasurer := &countingMeasurer{width: 40, height: 20}
	outside := NewCustomView(ctx, outsideMeasurer)
	outside.SetSize(40, 20)
	boundary := NewFrameLayout(ctx)
	boundary.SetSize(120, 40)
	boundary.SetRelayoutBoundary(true)
	insideMeasurer := &countingMeasurer{width: 20, height: 20}
	inside := NewCustomView(ctx, insideMeasurer)
	inside.SetSize(20, 20)
	boundary.AddView(inside)
	column.AddView(outside)
	column.AddView(boundary)
	root.SetContent(column)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	outsideCount := outsideMeasurer.measures
	insideCount := insideMeasurer.measures
	inside.SetWidth(40)
	host.Paint(canvas)
	if outsideMeasurer.measures != outsideCount {
		t.Fatalf("outside branch remeasured %d times", outsideMeasurer.measures-outsideCount)
	}
	if insideMeasurer.measures == insideCount {
		t.Fatal("inside branch was not measured")
	}
}

func TestStateApplyUsesNarrowerChildInvalidation(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	canvas.partial = true
	container := NewFrameLayout(ctx)
	child := NewTextView(ctx, "initial")
	child.SetSize(80, 20)
	container.AddView(child)
	root.SetContent(container)
	host := &ViewHost{root: root}
	state := NewState(0)
	state.Bind(container.View, StateReadDraw, func(value int) {
		child.SetTextNoLayout(fmt.Sprintf("value %d", value))
	})
	host.Paint(canvas)
	state.Store(1)
	host.Paint(canvas)
	telemetry := host.LastFrameTelemetry()
	if telemetry.DamageRatio >= 1 {
		t.Fatalf("state apply widened damage to the anchor: %+v", telemetry)
	}
}

func TestSceneReplayUsesTranslatedLocalBounds(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 100)
	canvas.partial = true
	parent := NewFrameLayout(ctx)
	child := NewCustomView(ctx, &countingDrawable{width: 40})
	child.SetSize(40, 20)
	parent.AddView(child)
	root.SetContent(parent)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	child.SetTranslation(150, 0)
	host.Paint(canvas)

	scene := host.LastFrameScene()
	replay := &clipBoundsCanvas{clip: Rect{Left: 145, Top: 0, Right: 200, Bottom: 40}}
	scene.Replay(replay)
	found := false
	for _, call := range replay.calls {
		if call.op == "rect" && call.paint.Color == RGB(10, 20, 30) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("translated child was incorrectly rejected by snapshot culling")
	}
}
