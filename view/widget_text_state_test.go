package view

import "testing"

func TestTextViewStateCoalescesUntilFrameCommit(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 40)
	text := NewTextView(ctx, "a")
	root.SetContent(text)
	root.Process()
	oldWidth := text.measuredW

	text.SetText("aa")
	text.SetText("aaa")
	text.SetText("aa")
	if text.GetText() != "aa" {
		t.Fatalf("View state = %q, want aa", text.GetText())
	}
	if text.measuredW != oldWidth {
		t.Fatal("state write changed UI before frame commit")
	}
	root.Process()
	if text.GetText() != "aa" || text.measuredW <= 0 {
		t.Fatalf("committed text state = %q width=%v", text.GetText(), text.measuredW)
	}
}

func TestTextViewNoLayoutStillWaitsForFrame(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 40)
	text := NewTextView(ctx, "a")
	root.SetContent(text)
	root.Process()
	oldWidth := text.measuredW

	text.SetTextNoLayout("longer")
	if text.GetText() != "longer" || text.measuredW != oldWidth {
		t.Fatal("no-layout text changed UI before frame commit")
	}
	if got := root.queue.Pending(); got != RefreshDraw {
		t.Fatalf("pending = %v, want draw", got)
	}
	root.Process()
	if text.GetText() != "longer" {
		t.Fatalf("committed text = %q", text.GetText())
	}
}

func TestTextViewAppendOnlyUpdatesStateBeforeFrame(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 40)
	text := NewTextView(ctx, "a")
	root.SetContent(text)
	root.Process()
	oldWidth := text.measuredW

	text.Append("a")
	text.Append("a")
	if text.GetText() != "aaa" || text.measuredW != oldWidth {
		t.Fatalf("append changed UI before frame: text=%q width=%v",
			text.GetText(), text.measuredW)
	}
	root.Process()
	if text.GetText() != "aaa" || text.measuredW <= 0 {
		t.Fatalf("append did not commit: text=%q width=%v",
			text.GetText(), text.measuredW)
	}
}
