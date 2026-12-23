package view

import (
	"testing"

	"github.com/chuccp/go-view/event"
)

type panicTestContext struct {
	*testContext
	panics []any
}

func (c *panicTestContext) ReportPanic(recovered any) {
	c.panics = append(c.panics, recovered)
}

func TestViewEventSubscriptionsRunMultipleListeners(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 120)
	button := NewButton(ctx, "Run")
	var calls []string
	first := button.OnEvent(EventClick, func(*Event) {
		calls = append(calls, "first")
	})
	second := button.OnEvent(EventClick, func(*Event) {
		calls = append(calls, "second")
	})
	root.SetContent(button)

	if !button.PerformClick() || len(calls) != 2 ||
		calls[0] != "first" || calls[1] != "second" {
		t.Fatalf("initial calls = %v", calls)
	}
	calls = nil
	if !first.Pause() || first.State() != event.SubscriptionPaused {
		t.Fatalf("paused state = %v", first.State())
	}
	button.PerformClick()
	if len(calls) != 1 || calls[0] != "second" {
		t.Fatalf("paused calls = %v", calls)
	}
	calls = nil
	if !first.Resume() || first.State() != event.SubscriptionActive {
		t.Fatalf("resumed state = %v", first.State())
	}
	button.PerformClick()
	if len(calls) != 2 {
		t.Fatalf("resumed calls = %v", calls)
	}
	calls = nil
	second.Cancel()
	second.Cancel()
	if second.State() != event.SubscriptionClosed || second.Resume() {
		t.Fatalf("cancelled state = %v", second.State())
	}
	button.PerformClick()
	if len(calls) != 1 || calls[0] != "first" {
		t.Fatalf("cancelled calls = %v", calls)
	}
	first.Cancel()
}

func TestViewEventSubscriptionFollowsAttachLifetime(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 120)
	frame := NewFrameLayout(ctx)
	button := NewButton(ctx, "Run")
	frame.AddView(button)
	subscription := button.Subscribe(EventClick, func(*Event) {})

	if subscription.State() != event.SubscriptionPaused {
		t.Fatalf("initial detached state = %v", subscription.State())
	}
	root.SetContent(frame)
	if subscription.State() != event.SubscriptionActive {
		t.Fatalf("attached state = %v", subscription.State())
	}
	frame.RemoveView(button)
	if subscription.State() != event.SubscriptionPaused {
		t.Fatalf("detached state = %v", subscription.State())
	}
	frame.AddView(button)
	if subscription.State() != event.SubscriptionActive {
		t.Fatalf("reattached state = %v", subscription.State())
	}

	subscription.Pause()
	frame.RemoveView(button)
	frame.AddView(button)
	if subscription.State() != event.SubscriptionPaused {
		t.Fatalf("manual pause did not survive detach: %v", subscription.State())
	}
	subscription.Resume()
	if subscription.State() != event.SubscriptionActive {
		t.Fatalf("manual resume state = %v", subscription.State())
	}

	root.SetContent(NewTextView(ctx, "replacement"))
	if subscription.State() != event.SubscriptionClosed {
		t.Fatalf("replaced tree state = %v", subscription.State())
	}
}

func TestViewEventSubscriptionReentrantCancelAndFilter(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 120)
	button := NewButton(ctx, "Run")
	root.SetContent(button)

	calls := 0
	var second event.Subscription
	first := button.OnEvent(EventClick, func(*Event) {
		calls++
		second.Cancel()
	})
	second = button.OnEvent(EventClick, func(*Event) {
		calls++
	})
	button.PerformClick()
	if calls != 1 {
		t.Fatalf("reentrant cancel calls = %d", calls)
	}
	first.Cancel()

	filterCalls := 0
	filter := button.SubscribeFilter(EventClick, func(*Event) bool {
		filterCalls++
		return false
	})
	filter.Pause()
	button.PerformClick()
	if filterCalls != 0 {
		t.Fatalf("paused filter calls = %d", filterCalls)
	}
	filter.Resume()
	button.PerformClick()
	if filterCalls != 1 {
		t.Fatalf("resumed filter calls = %d", filterCalls)
	}
	filter.Cancel()
}

func TestViewEventListenerPanicDoesNotStopOtherListeners(t *testing.T) {
	ctx := &panicTestContext{testContext: &testContext{}}
	root, _ := newTestRoot(ctx, 240, 120)
	button := NewButton(ctx, "Run")
	root.SetContent(button)
	first := button.OnEvent(EventClick, func(*Event) {
		panic("first")
	})
	secondCalls := 0
	second := button.OnEvent(EventClick, func(*Event) {
		secondCalls++
	})
	defer first.Cancel()
	defer second.Cancel()

	button.PerformClick()
	if len(ctx.panics) != 1 || secondCalls != 1 {
		t.Fatalf("panics=%v second calls=%d", ctx.panics, secondCalls)
	}
}
