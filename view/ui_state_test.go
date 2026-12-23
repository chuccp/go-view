package view

import (
	"reflect"
	"testing"
)

func TestStateEqualityAndFrameCoalescing(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	target := NewView(ctx)
	target.SetSize(40, 20)
	host.SetContentView(target)

	state := NewState(0, func(left, right int) bool { return left == right })
	var applied []int
	state.Bind(target, StateReadDraw, func(value int) {
		applied = append(applied, value)
	})

	host.Paint(&fakeCanvas{})
	if !state.Store(1) || !state.Store(2) {
		t.Fatal("distinct state writes were suppressed")
	}
	if state.Store(2) {
		t.Fatal("equal state write was not suppressed")
	}
	host.Paint(&fakeCanvas{})

	if want := []int{0, 2}; !reflect.DeepEqual(applied, want) {
		t.Fatalf("applied = %v, want %v", applied, want)
	}
	if telemetry := host.LastFrameTelemetry(); telemetry.LayoutCount != 0 {
		t.Fatalf("draw state ran layout %d times", telemetry.LayoutCount)
	}
}

func TestStateLayoutReaderTriggersOneLayout(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	target := NewView(ctx)
	target.SetSize(40, 20)
	host.SetContentView(target)

	state := NewState(10)
	state.Bind(target, StateReadLayout, func(int) {})
	host.Paint(&fakeCanvas{})
	host.Paint(&fakeCanvas{})

	state.Store(20)
	host.Paint(&fakeCanvas{})
	if telemetry := host.LastFrameTelemetry(); telemetry.LayoutCount != 1 {
		t.Fatalf("layout state ran %d layouts, want 1", telemetry.LayoutCount)
	}
}

func TestClosedStateBindingStopsApplying(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	state := NewState(1)
	calls := 0
	binding := state.Bind(target, StateReadDraw, func(int) { calls++ })
	host.Paint(&fakeCanvas{})
	binding.Close()
	state.Store(2)
	host.Paint(&fakeCanvas{})
	if calls != 1 {
		t.Fatalf("closed binding applied %d times, want 1", calls)
	}
}

func TestStatePropertyReaderDoesNotRecordLocalCommands(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	drawable := &countingDrawable{width: 40}
	target := NewCustomView(ctx, drawable)
	target.SetSize(40, 20)
	host.SetContentView(target)
	state := NewState(0)
	state.Bind(target, StateReadProperty, func(value int) {
		target.SetTranslation(float32(value), 0)
	})
	host.Paint(&fakeCanvas{})
	state.Store(12)
	host.Paint(&fakeCanvas{})
	if drawable.draws != 1 {
		t.Fatalf("property state recorded local commands: draws=%d", drawable.draws)
	}
	if telemetry := host.LastFrameTelemetry(); telemetry.LayoutCount != 0 {
		t.Fatalf("property state ran layout: %+v", telemetry)
	}
}
