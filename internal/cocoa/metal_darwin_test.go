//go:build darwin

package cocoa

import (
	"testing"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func TestMetalFrameStatsConfig(t *testing.T) {
	cases := []struct {
		value     string
		enabled   bool
		threshold time.Duration
	}{
		{"", false, 0},
		{"1", true, 8 * time.Millisecond},
		{"all", true, 0},
		{"2.5", true, 2500 * time.Microsecond},
		{"nope", true, 8 * time.Millisecond},
	}
	for _, tc := range cases {
		got := parseMetalFrameStats(tc.value)
		if got.enabled != tc.enabled || got.threshold != tc.threshold {
			t.Fatalf("parseMetalFrameStats(%q) = %+v, want enabled=%v threshold=%s", tc.value, got, tc.enabled, tc.threshold)
		}
	}
}

func TestMetalInstanceLayoutIsCompact(t *testing.T) {
	if got := unsafe.Sizeof(metalInstance{}); got != 144 {
		t.Fatalf("metalInstance size = %d, want 144 bytes", got)
	}
}

func TestMetalDrawablePrefetcherCanStartAndStop(t *testing.T) {
	previous := metalNextDrawable
	metalNextDrawable = func(uintptr) uintptr { return 0 }
	t.Cleanup(func() { metalNextDrawable = previous })

	prefetcher := newMetalDrawablePrefetcher(1)
	prefetcher.prefetch()
	if drawable := prefetcher.take(); drawable != 0 {
		t.Fatalf("drawable = %x, want 0", drawable)
	}
	prefetcher.stopAndDrain()
}

func TestMetalDrawGroupsSelectSpecializedPipelines(t *testing.T) {
	renderer := &metalRenderer{
		pipeline:      11,
		shapePipeline: 12,
		imagePipeline: 13,
		textPipeline:  14,
	}
	commands := []metalCommand{{texture: 0}, {texture: 1}, {texture: 2}}
	instances := []metalInstance{
		{params: [2]float32{0, 0}},
		{params: [2]float32{2, 0}},
		{params: [2]float32{3, 0}},
	}
	groups := renderer.drawGroups(commands, instances)
	want := []metalDrawClass{metalDrawShape, metalDrawImage, metalDrawText}
	if len(groups) != len(want) {
		t.Fatalf("groups = %+v, want %d", groups, len(want))
	}
	for i := range want {
		if groups[i].class != want[i] {
			t.Fatalf("group %d class = %d, want %d", i, groups[i].class, want[i])
		}
		if got := renderer.pipelineFor(groups[i].class); got == 0 || got == renderer.pipeline {
			t.Fatalf("group %d did not select a specialized pipeline: %d", i, got)
		}
	}

	mixed := renderer.drawGroups(
		[]metalCommand{{texture: 3}, {texture: 3}},
		[]metalInstance{
			{params: [2]float32{0, 0}},
			{params: [2]float32{2, 0}},
		},
	)
	if len(mixed) != 1 || mixed[0].class != metalDrawMixed ||
		renderer.pipelineFor(mixed[0].class) != renderer.pipeline {
		t.Fatalf("mixed batch = %+v, want generic pipeline", mixed)
	}
}

func TestCoreTextGlyphShapingAndRasterization(t *testing.T) {
	found := false
	ok := shapeTextGlyphs("123.45", view.Paint{TextSize: 14}, func(glyphs []shapedGlyph, size view.Size) bool {
		if size.Width <= 0 || size.Height <= 0 {
			return false
		}
		for _, glyph := range glyphs {
			mask, ok := rasterizeGlyph(glyph.font, glyph.id, 2, 0)
			if !ok {
				continue
			}
			found = len(mask.pixels) > 0 && mask.pixelWidth > 0 && mask.pixelHeight > 0
			return true
		}
		return false
	})
	if !ok || !found {
		t.Fatal("CoreText glyph shaping or rasterization failed")
	}
}

func TestTextAtlasUVUsesOriginAndSize(t *testing.T) {
	atlas := &metalTextAtlas{
		texture: metalTexture{width: 2048, height: 1024},
	}
	entry := &metalTextEntry{
		atlas:  atlas,
		x:      256,
		y:      128,
		width:  100,
		height: 40,
	}
	got := textAtlasUV(entry)
	want := [4]float32{0.125, 0.125, 100.0 / 2048.0, 40.0 / 1024.0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("textAtlasUV()[%d] = %v, want %v (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestTextAtlasAllocatorPacksRowsWithoutOverlap(t *testing.T) {
	atlas := &metalTextAtlas{}
	firstX, firstY, ok := atlas.allocate(180, 32)
	if !ok {
		t.Fatal("first allocation failed")
	}
	secondX, secondY, ok := atlas.allocate(120, 24)
	if !ok {
		t.Fatal("second allocation failed")
	}
	if firstY != secondY || secondX < firstX+180 {
		t.Fatalf("row allocations overlap: first=(%d,%d) second=(%d,%d)", firstX, firstY, secondX, secondY)
	}
	thirdX, thirdY, ok := atlas.allocate(2000, 20)
	if !ok {
		t.Fatal("wide allocation failed")
	}
	if thirdX != 0 || thirdY <= firstY+32 {
		t.Fatalf("wide allocation did not start the next row: (%d,%d)", thirdX, thirdY)
	}
}

func TestPackAlphaMaskUsesCoverageOnly(t *testing.T) {
	rgba := []byte{
		255, 255, 255, 1, 0, 0, 0, 2, 9, 9, 9, 9,
		255, 255, 255, 200, 0, 0, 0, 201, 9, 9, 9, 202,
	}
	got := packAlphaMask(rgba, 3, 2, 12)
	want := []byte{1, 2, 9, 200, 201, 202}
	if len(got) != len(want) {
		t.Fatalf("mask length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mask[%d] = %d, want %d (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestMetalRegionsClipPrimitivesIndependently(t *testing.T) {
	canvas := &metalWindowCanvas{
		renderer: &metalRenderer{scale: 2},
		state:    metalCanvasState{clip: view.Rect{Right: 200, Bottom: 100}},
		regions: []view.Rect{
			{Left: 10, Top: 10, Right: 30, Bottom: 30},
			{Left: 120, Top: 10, Right: 150, Bottom: 30},
		},
	}
	canvas.appendInstance(metalInstance{}, 0, view.Rect{Right: 40, Bottom: 20})
	if len(canvas.commands) != 1 {
		t.Fatalf("commands = %d, want one clipped instance", len(canvas.commands))
	}
	got := canvas.instances[0].clip
	want := [4]float32{20, 20, 60, 60}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("clip[%d] = %v, want %v (all=%v)", i, got[i], want[i], got)
		}
	}
	canvas.appendInstance(metalInstance{}, 0, view.Rect{Left: 60, Right: 80, Bottom: 20})
	if len(canvas.commands) != 1 {
		t.Fatalf("primitive outside dirty regions was recorded: %d commands", len(canvas.commands))
	}
}

func TestMergeMetalRectsKeepsDistantDamage(t *testing.T) {
	got := mergeMetalRects([]view.Rect{
		{Left: 0, Top: 0, Right: 20, Bottom: 20},
		{Left: 100, Top: 0, Right: 120, Bottom: 20},
		{Left: 110, Top: 10, Right: 130, Bottom: 30},
	}, 8)
	if len(got) != 2 {
		t.Fatalf("merged regions = %+v, want two regions", got)
	}
	if got[1].Right != 130 || got[1].Bottom != 30 {
		t.Fatalf("overlapping regions were not merged: %+v", got)
	}
}

func metalSolidInstance(x, y, w, h, alpha, radius float32) metalInstance {
	return metalInstance{
		rect:   [4]float32{x, y, w, h},
		color:  [4]float32{1, 1, 1, alpha},
		radius: radius,
		clip:   [4]float32{0, 0, 200, 200},
	}
}

func TestMetalOcclusionCullsCoveredDraws(t *testing.T) {
	renderer := &metalRenderer{}
	commands := []metalCommand{{texture: 1}, {texture: 2}, {texture: 3}}
	instances := []metalInstance{
		metalSolidInstance(10, 10, 20, 20, 1, 0),
		metalSolidInstance(10, 10, 20, 20, 1, 0),
		metalSolidInstance(100, 100, 20, 20, 1, 0),
	}
	gotCommands, gotInstances := renderer.cullFrame(commands, instances)
	if len(gotCommands) != 2 || len(gotInstances) != 2 {
		t.Fatalf("culled draws = %d/%d, want 2", len(gotCommands), len(gotInstances))
	}
	if gotCommands[0].texture != 2 || gotCommands[1].texture != 3 {
		t.Fatalf("kept commands = %+v, want textures 2 and 3", gotCommands)
	}
	if renderer.culledDraws != 1 {
		t.Fatalf("culled count = %d, want 1", renderer.culledDraws)
	}
}

func TestMetalOcclusionKeepsVisibleEdges(t *testing.T) {
	renderer := &metalRenderer{}
	commands := []metalCommand{{texture: 1}, {texture: 2}}
	instances := []metalInstance{
		metalSolidInstance(10, 10, 20, 20, 1, 0),
		metalSolidInstance(10, 10, 20, 20, 1, 4),
	}
	gotCommands, _ := renderer.cullFrame(commands, instances)
	if len(gotCommands) != 2 {
		t.Fatalf("rounded occluder culled covered draw: %+v", gotCommands)
	}
}

func TestMetalOcclusionSplitsLargePartiallyCoveredDraw(t *testing.T) {
	renderer := &metalRenderer{}
	commands := []metalCommand{{texture: 1}, {texture: 2}}
	instances := []metalInstance{
		metalSolidInstance(0, 0, 300, 300, 1, 0),
		metalSolidInstance(50, 50, 100, 100, 1, 0),
	}
	gotCommands, gotInstances := renderer.splitOccludedFrame(commands, instances, 1)
	if len(gotCommands) < 5 || len(gotCommands) != len(gotInstances) {
		t.Fatalf("split frame commands=%d instances=%d, want at least 5", len(gotCommands), len(gotInstances))
	}
	if renderer.splitDraws != 1 {
		t.Fatalf("split count = %d, want 1", renderer.splitDraws)
	}
	panel := view.Rect{Left: 50, Top: 50, Right: 150, Bottom: 150}
	for i := 0; i < len(gotInstances)-1; i++ {
		part := metalClipRect(gotInstances[i])
		if !metalRectEmpty(intersectMetalRect(part, panel)) {
			t.Fatalf("background fragment %d still overlaps panel: %+v", i, part)
		}
	}
}

func TestMetalReorderCombinesNonOverlappingTextBatches(t *testing.T) {
	renderer := &metalRenderer{boundsBuckets: make(map[int64][]view.Rect)}
	commands := []metalCommand{
		{texture: 0},
		{texture: 9},
		{texture: 0},
		{texture: 9},
	}
	instances := []metalInstance{
		metalSolidInstance(0, 0, 40, 20, 1, 0),
		metalSolidInstance(0, 0, 0, 0, 1, 0),
	}
	instances[1] = metalSolidInstance(4, 2, 20, 12, 1, 0)
	instances[1].params[0] = 3
	instances = append(instances,
		metalSolidInstance(40, 0, 40, 20, 1, 0),
		metalSolidInstance(44, 2, 20, 12, 1, 0),
	)
	instances[3].params[0] = 3
	gotCommands, gotInstances := renderer.reorderFrame(commands, instances)
	if len(gotCommands) != 4 || len(gotInstances) != 4 {
		t.Fatalf("reordered draw count = %d/%d", len(gotCommands), len(gotInstances))
	}
	if gotCommands[0].texture != 0 || gotCommands[1].texture != 0 ||
		gotCommands[2].texture != 9 || gotCommands[3].texture != 9 {
		t.Fatalf("reordered textures = %+v, want shape, shape, text, text", gotCommands)
	}
	groups := renderer.drawGroups(gotCommands, gotInstances)
	if len(groups) != 2 {
		t.Fatalf("draw groups = %d, want 2: %+v", len(groups), groups)
	}
}

func TestMetalStrokeUsesBandsForLargeRings(t *testing.T) {
	renderer := &metalRenderer{scale: 1}
	canvas := &metalWindowCanvas{
		renderer: renderer,
		state:    metalCanvasState{clip: view.Rect{Right: 400, Bottom: 300}},
	}
	canvas.appendShape(
		view.Rect{Left: 20, Top: 20, Right: 380, Bottom: 280},
		12,
		view.Paint{Color: view.RGB(255, 255, 255), StrokeWidth: 3},
		0,
	)
	if len(canvas.commands) != 4 {
		t.Fatalf("large stroke commands = %d, want four bands", len(canvas.commands))
	}

	small := &metalWindowCanvas{
		renderer: renderer,
		state:    metalCanvasState{clip: view.Rect{Right: 100, Bottom: 100}},
	}
	small.appendShape(
		view.Rect{Left: 10, Top: 10, Right: 40, Bottom: 40},
		4,
		view.Paint{Color: view.RGB(255, 255, 255), StrokeWidth: 2},
		0,
	)
	if len(small.commands) != 1 {
		t.Fatalf("small stroke commands = %d, want one quad", len(small.commands))
	}
}

func TestCompareMetalFramesFindsMovedDraw(t *testing.T) {
	oldCommands := []metalCommand{{texture: 7}}
	newCommands := []metalCommand{{texture: 7}}
	oldInstances := []metalInstance{metalSolidInstance(10, 10, 20, 20, 1, 0)}
	newInstances := []metalInstance{metalSolidInstance(60, 10, 20, 20, 1, 0)}
	damage, same := compareMetalFrames(oldCommands, oldInstances, newCommands, newInstances, 1)
	if same || len(damage) != 2 {
		t.Fatalf("scene diff same=%v damage=%+v, want two regions", same, damage)
	}
	if _, same := compareMetalFrames(newCommands, newInstances, newCommands, newInstances, 1); !same {
		t.Fatal("identical scenes were reported as changed")
	}
}
