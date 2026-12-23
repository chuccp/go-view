package view

import (
	"fmt"
	"math"
	"testing"
)

type filterCanvas struct {
	fakeCanvas
	active     int
	maxActive  int
	filterLogs []string
}

func (c *filterCanvas) BeginFilter(bounds Rect, filters []Filter) {
	c.active++
	c.maxActive = max(c.maxActive, c.active)
	c.filterLogs = append(c.filterLogs, fmt.Sprintf("begin:%v", filters))
}

func (c *filterCanvas) EndFilter() {
	c.filterLogs = append(c.filterLogs, "end")
	c.active--
}

func (c *filterCanvas) BackdropFilter(bounds Rect, filters []Filter) {
	c.filterLogs = append(c.filterLogs, fmt.Sprintf("backdrop:%v", filters))
}

func (c *filterCanvas) ClipRoundRectRadii(rect Rect, radii CornerRadii) {
	c.filterLogs = append(c.filterLogs, "clip-round-rect")
	c.fakeCanvas.ClipRoundRectRadii(rect, radii)
}

func TestContentFiltersIsolateNestedSubtreesInOrder(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 160, 100, nil)
	outer := NewFrameLayout(ctx)
	outer.SetSize(160, 100)
	outer.SetFilters(Filter{Blur: 4})
	inner := NewFrameLayout(ctx)
	inner.SetSize(120, 80)
	inner.SetFilters(Filter{Grayscale: 1})
	leaf := NewView(ctx)
	leaf.SetSize(80, 50)
	leaf.SetBackgroundColor(RGB(20, 40, 60))
	inner.AddView(leaf)
	outer.AddView(inner)
	host.SetContentView(outer)

	canvas := &filterCanvas{}
	host.Paint(canvas)
	if canvas.save != 0 || canvas.active != 0 {
		t.Fatalf("unbalanced filter canvas state: save=%d active=%d", canvas.save, canvas.active)
	}
	if canvas.maxActive != 2 {
		t.Fatalf("maximum nested filters = %d, want 2; log=%v", canvas.maxActive, canvas.filterLogs)
	}
	want := []string{
		`begin:[{4 0 0 0 0 0 0}]`,
		`begin:[{0 0 0 0 1 0 0}]`,
		"end",
		"end",
	}
	if len(canvas.filterLogs) != len(want) {
		t.Fatalf("filter log = %v, want %v", canvas.filterLogs, want)
	}
	for index := range want {
		if canvas.filterLogs[index] != want[index] {
			t.Fatalf("filter log[%d] = %q, want %q; all=%v",
				index, canvas.filterLogs[index], want[index], canvas.filterLogs)
		}
	}
}

func TestSetFiltersNormalizesValuesAndDropsIdentity(t *testing.T) {
	view := NewView(&testContext{})
	view.SetFilters(
		Filter{Blur: -4},
		Filter{Blur: 3, Brightness: 2, Contrast: -2, Saturation: 4, Grayscale: -1, Sepia: 3},
		Filter{Brightness: float32(math.NaN())},
	)
	if len(view.contentFilters) != 1 {
		t.Fatalf("normalized filters = %#v", view.contentFilters)
	}
	got := view.contentFilters[0]
	if got.Blur != 3 || got.Brightness != 1 || got.Contrast != -1 ||
		got.Saturation != 1 || got.Grayscale != 0 || got.Sepia != 1 {
		t.Fatalf("normalized filter = %#v", got)
	}
}

func TestFilteredSceneWithOverlayRestoresCanvasState(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 140, 90, nil)
	scroll := NewScrollView(ctx)
	scroll.SetFilters(Filter{Blur: 2, Brightness: 0.1})
	content := NewView(ctx)
	content.SetSize(60, 120)
	scroll.AddView(content)
	host.SetContentView(scroll)

	canvas := &filterCanvas{}
	host.Paint(canvas)
	if canvas.save != 0 || canvas.active != 0 {
		t.Fatalf("scene replay left filter or save state open: save=%d active=%d log=%v",
			canvas.save, canvas.active, canvas.filterLogs)
	}
	if len(canvas.filterLogs) != 2 ||
		canvas.filterLogs[0] != `begin:[{2 0.1 0 0 0 0 0}]` ||
		canvas.filterLogs[1] != "end" {
		t.Fatalf("filter replay log = %v", canvas.filterLogs)
	}
}

func TestBackdropFilterIsClippedToRoundedView(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	card := NewView(ctx)
	card.SetSize(64, 40)
	card.SetRadius(12)
	card.SetBackdropFilters(Filter{Grayscale: 1})
	host.SetContentView(card)

	canvas := &filterCanvas{}
	host.Paint(canvas)
	clipIndex, filterIndex := -1, -1
	for index, entry := range canvas.filterLogs {
		switch entry {
		case "clip-round-rect":
			if clipIndex < 0 {
				clipIndex = index
			}
		case `backdrop:[{0 0 0 0 1 0 0}]`:
			filterIndex = index
		}
	}
	if clipIndex < 0 || filterIndex <= clipIndex {
		t.Fatalf("backdrop filter was not clipped before sampling: %v", canvas.filterLogs)
	}
}

func TestBackdropFilterChangesReRecordLocalCommands(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 70, nil)
	card := NewView(ctx)
	card.SetSize(60, 40)
	host.SetContentView(card)
	host.Paint(&fakeCanvas{})

	card.SetBackdropFilters(Filter{Grayscale: 1})
	canvas := &filterCanvas{}
	host.Paint(canvas)
	found := false
	for _, entry := range canvas.filterLogs {
		if entry == `backdrop:[{0 0 0 0 1 0 0}]` {
			found = true
		}
	}
	if !found {
		t.Fatalf("backdrop change reused stale commands: %v", canvas.filterLogs)
	}
}

func TestFrameSceneReportsFilterCapabilitiesAndForcesFullDraw(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 70, nil)
	view := NewView(ctx)
	view.SetSize(80, 50)
	view.SetFilters(Filter{Contrast: 0.2})
	view.SetBackdropFilters(Filter{Blur: 3})
	host.SetContentView(view)

	host.Paint(&fakeCanvas{partial: true})
	scene := host.LastFrameScene()
	if scene == nil {
		t.Fatal("missing frame scene")
	}
	required := scene.RequiredCapabilities()
	if !required.ContentFilters || !required.BackdropFilters {
		t.Fatalf("required capabilities = %+v", required)
	}
	unsupported := scene.UnsupportedCapabilities()
	if !unsupported.ContentFilters || !unsupported.BackdropFilters {
		t.Fatalf("unsupported capabilities = %+v", unsupported)
	}
	if missing := scene.UnsupportedCapabilitiesFor(&filterCanvas{}); !missing.Empty() {
		t.Fatalf("supported replay target reported missing features: %+v", missing)
	}
	if missing := scene.UnsupportedCapabilitiesFor(&fakeCanvas{}); !missing.ContentFilters ||
		!missing.BackdropFilters {
		t.Fatalf("unsupported replay target did not report missing features: %+v", missing)
	}
	if scene.Partial || !host.LastFrameTelemetry().FullRedraw {
		t.Fatalf("filtered frame remained partial: scene=%+v telemetry=%+v",
			scene, host.LastFrameTelemetry())
	}
	if scene.Damage.Width() != 120 || scene.Damage.Height() != 70 {
		t.Fatalf("filtered frame damage = %+v, want full window", scene.Damage)
	}

	scene.Partial = true
	scene.Damage = Rect{Left: 10, Top: 10, Right: 20, Bottom: 20}
	supported := &filterCanvas{}
	scene.Replay(supported)
	if len(supported.calls) > 0 &&
		supported.calls[0].op == "clip" &&
		supported.calls[0].rect == scene.Damage {
		t.Fatal("filtered scene honored a partial damage clip")
	}
}

func TestSupportedFilterCanvasReportsNoUnsupportedFeatures(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 90, 60, nil)
	view := NewView(ctx)
	view.SetFilters(Filter{Grayscale: 1})
	view.SetBackdropFilters(Filter{Blur: 1})
	host.SetContentView(view)
	host.Paint(&filterCanvas{})
	scene := host.LastFrameScene()
	if scene == nil {
		t.Fatal("missing frame scene")
	}
	if unsupported := scene.UnsupportedCapabilities(); !unsupported.Empty() {
		t.Fatalf("supported canvas reported unsupported effects: %+v", unsupported)
	}
}

func TestContentFilterOverNativeSurfaceIsNeverReportedAsComplete(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 180, 120, nil)
	root := NewFrameLayout(ctx)
	root.SetSize(180, 120)
	root.SetFilters(Filter{Blur: 3})
	web := NewWebView(ctx)
	web.SetSize(120, 80)
	root.AddView(web)
	host.SetContentView(root)

	host.Paint(&filterCanvas{})
	scene := host.LastFrameScene()
	if scene == nil {
		t.Fatal("missing frame scene")
	}
	required := scene.RequiredCapabilities()
	if !required.ContentFilters || !required.NativeSurfaceFilters {
		t.Fatalf("native-surface filter requirements = %+v", required)
	}
	unsupported := scene.UnsupportedCapabilities()
	if !unsupported.NativeSurfaceFilters {
		t.Fatalf("native-surface filter was reported complete: %+v", unsupported)
	}
	if missing := scene.UnsupportedCapabilitiesFor(&filterCanvas{}); !missing.NativeSurfaceFilters {
		t.Fatalf("alternate Canvas hid native-surface limitation: %+v", missing)
	}
}

func TestBlurredTextShadowUsesSceneFilterPipeline(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 140, 60, nil)
	text := NewTextView(ctx, "shadow")
	text.SetSize(120, 50)
	text.SetTextSize(18)
	text.SetTextShadows(TextShadow{
		OffsetX: 2, OffsetY: 3, Blur: 4, Color: RGBA(0, 0, 0, 0.6),
	})
	host.SetContentView(text)

	canvas := &filterCanvas{}
	host.Paint(canvas)
	if canvas.save != 0 || canvas.active != 0 {
		t.Fatalf("text filter state = save:%d active:%d log:%v",
			canvas.save, canvas.active, canvas.filterLogs)
	}
	if len(canvas.filterLogs) != 2 ||
		canvas.filterLogs[0] != `begin:[{4 0 0 0 0 0 0}]` ||
		canvas.filterLogs[1] != "end" {
		t.Fatalf("text shadow filter log = %v", canvas.filterLogs)
	}
	scene := host.LastFrameScene()
	if scene == nil || !scene.RequiredCapabilities().ContentFilters {
		t.Fatalf("text shadow requirements = %+v", scene.RequiredCapabilities())
	}
	if unsupported := scene.UnsupportedCapabilities(); !unsupported.Empty() {
		t.Fatalf("supported text shadow canvas reported: %+v", unsupported)
	}

	unsupportedHost := NewViewHost(ctx, 140, 60, nil)
	unsupportedText := NewTextView(ctx, "shadow")
	unsupportedText.SetSize(120, 50)
	unsupportedText.SetTextSize(18)
	unsupportedText.SetTextShadows(TextShadow{
		OffsetX: 2, OffsetY: 3, Blur: 4, Color: RGBA(0, 0, 0, 0.6),
	})
	unsupportedHost.SetContentView(unsupportedText)
	unsupportedHost.Paint(&fakeCanvas{})
	scene = unsupportedHost.LastFrameScene()
	if scene == nil || !scene.UnsupportedCapabilities().ContentFilters {
		t.Fatalf("non-filter canvas did not report unsupported text blur: %+v",
			scene.UnsupportedCapabilities())
	}
}
