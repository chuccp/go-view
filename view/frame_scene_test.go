package view

import "testing"

func TestFrameSceneRemainsImmutableAfterViewChanges(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	text := NewTextView(ctx, "before")
	host.SetContentView(text)
	host.Paint(&fakeCanvas{})

	scene := host.LastFrameScene()
	if scene == nil || scene.CommandCount() == 0 {
		t.Fatal("paint did not publish a frame scene")
	}
	first := &fakeCanvas{}
	scene.Replay(first)
	if !fakeCanvasHasText(first, "before") {
		t.Fatal("frame scene did not contain the painted text")
	}

	text.SetText("after")
	second := &fakeCanvas{}
	scene.Replay(second)
	if fakeCanvasHasText(second, "after") || !fakeCanvasHasText(second, "before") {
		t.Fatal("published frame scene observed mutable View state")
	}

	host.Paint(&fakeCanvas{})
	if next := host.LastFrameScene(); next == nil || next.Generation <= scene.Generation {
		t.Fatal("next paint did not publish a newer frame generation")
	}
}

func fakeCanvasHasText(canvas *fakeCanvas, text string) bool {
	for _, call := range canvas.calls {
		if call.op == "text" && call.text == text {
			return true
		}
	}
	return false
}

func TestSceneMailboxKeepsLatestUnconsumedScene(t *testing.T) {
	mailbox := NewSceneMailbox()
	first := &FrameScene{Generation: 1}
	second := &FrameScene{Generation: 2}
	if !mailbox.Publish(first) || !mailbox.Publish(second) {
		t.Fatal("scene publication was rejected")
	}
	select {
	case <-mailbox.Notify():
	default:
		t.Fatal("scene publication did not signal the consumer")
	}
	if got := mailbox.Take(); got != second {
		t.Fatalf("latest scene = %#v, want generation 2", got)
	}
	if mailbox.Replaced() != 1 {
		t.Fatalf("replaced scenes = %d, want 1", mailbox.Replaced())
	}
	mailbox.Close()
	if mailbox.Publish(&FrameScene{Generation: 3}) {
		t.Fatal("closed mailbox accepted a scene")
	}
}

func TestViewHostPublishesFrameSceneToSink(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 80, 30, nil)
	var published *FrameScene
	host.SetFrameSceneSink(func(scene *FrameScene) {
		published = scene
	})
	host.SetContentView(NewTextView(ctx, "scene"))
	host.Paint(&fakeCanvas{})
	if published == nil || published != host.LastFrameScene() {
		t.Fatal("view host did not publish the latest scene to its sink")
	}
}

func TestFrameKindsAndPresentReuse(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	text := NewTextView(ctx, "frame")
	host.SetContentView(text)
	published := 0
	host.SetFrameSceneSink(func(*FrameScene) { published++ })

	host.Paint(&fakeCanvas{})
	first := host.LastFrameScene()
	if first == nil || first.Kind != FrameStructural {
		t.Fatalf("first frame = %#v, want structural", first)
	}
	text.SetTextNoLayout("paint")
	host.Paint(&fakeCanvas{})
	second := host.LastFrameScene()
	if second == nil || second.Kind != FramePaint || second.Generation <= first.Generation {
		t.Fatalf("paint frame = %#v", second)
	}
	before := published
	host.Paint(&fakeCanvas{})
	if published != before {
		t.Fatal("present-only repaint published a new scene")
	}
}

func TestFrameSceneReplayFullIgnoresPartialDamage(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	host.SetContentView(NewTextView(ctx, "partial"))
	host.Paint(&fakeCanvas{partial: true})
	scene := host.LastFrameScene()
	if scene == nil {
		t.Fatal("missing frame scene")
	}
	scene.Partial = true
	scene.Damage = Rect{Left: 20, Top: 10, Right: 60, Bottom: 30}

	partial := &fakeCanvas{}
	scene.Replay(partial)
	if len(partial.calls) == 0 ||
		partial.calls[0].op != "clip" ||
		partial.calls[0].rect != scene.Damage {
		t.Fatalf("partial replay did not clip to damage: %+v", partial.calls)
	}

	full := &fakeCanvas{}
	scene.ReplayFull(full)
	if len(full.calls) == 0 ||
		full.calls[0].op == "clip" && full.calls[0].rect == scene.Damage {
		t.Fatalf("full replay retained partial damage clip: %+v", full.calls)
	}
	if !fakeCanvasHasText(full, "partial") {
		t.Fatal("full replay omitted scene content")
	}
}
