package view

import "testing"

func TestEventBubbling(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})

	var order []string
	btn.AddEventListener(EventMouseDown, func(e *Event) {
		order = append(order, "button")
		if e.Target != btn.BaseView() {
			t.Errorf("target = %p, want button", e.Target)
		}
		if e.CurrentTarget != btn.BaseView() {
			t.Errorf("current target = %p, want button", e.CurrentTarget)
		}
	})
	frame.AddEventListener(EventMouseDown, func(e *Event) {
		order = append(order, "frame")
		if e.CurrentTarget != frame.BaseView() {
			t.Errorf("current target = %p, want frame", e.CurrentTarget)
		}
	})

	root.SetContent(frame)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)

	if len(order) != 2 || order[0] != "button" || order[1] != "frame" {
		t.Fatalf("order = %v, want [button frame]", order)
	}
}

func TestStopPropagation(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})

	parentCalls := 0
	btn.AddEventListener(EventMouseDown, func(e *Event) {
		e.StopPropagation()
	})
	frame.AddEventListener(EventMouseDown, func(e *Event) {
		parentCalls++
	})

	root.SetContent(frame)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)

	if parentCalls != 0 {
		t.Fatalf("parent got %d calls after StopPropagation", parentCalls)
	}
}

func TestStopPropagationKeepsSameTargetListeners(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})

	second := 0
	parent := 0
	btn.AddEventListener(EventMouseDown, func(e *Event) { e.StopPropagation() })
	btn.AddEventListener(EventMouseDown, func(*Event) { second++ })
	frame.AddEventListener(EventMouseDown, func(*Event) { parent++ })

	root.SetContent(frame)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)

	if second != 1 {
		t.Fatalf("same-target listener calls = %d, want 1", second)
	}
	if parent != 0 {
		t.Fatalf("parent calls = %d, want 0", parent)
	}
}

func TestMouseCaptureCancelsClickOutside(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})
	clicks := 0
	btn.OnClick(func(*Event) { clicks++ })

	root.SetContent(frame)
	root.Process()

	root.mouseDown(10, 10, MouseLeft)
	root.mouseMove(250, 150)
	root.mouseUp(250, 150, MouseLeft)

	if clicks != 0 {
		t.Fatalf("clicks = %d after releasing outside", clicks)
	}
	if root.press != nil {
		t.Fatal("press was not cleared")
	}
}

func TestClickOnChildUsesClickableAncestor(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	card := NewFrameLayout(ctx)
	card.SetSize(200, 80)
	label := NewTextView(ctx, "card content")
	card.AddView(label, LayoutParams{Width: 160, Height: 40})
	parentClicks := 0
	card.OnClick(func(*Event) { parentClicks++ })

	root.SetContent(card)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)
	root.mouseUp(10, 10, MouseLeft)

	if parentClicks != 1 {
		t.Fatalf("parent clicks = %d, want 1", parentClicks)
	}

	root.mouseDown(190, 70, MouseLeft)
	root.mouseUp(190, 70, MouseLeft)
	if parentClicks != 2 {
		t.Fatalf("parent clicks after empty area = %d, want 2", parentClicks)
	}
}

func TestPreventDefaultSkipsFocusAndPress(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})
	btn.AddEventListener(EventMouseDown, func(e *Event) {
		e.PreventDefault()
	})

	root.SetContent(frame)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)

	if btn.HasFocus() {
		t.Fatal("button got focus despite PreventDefault")
	}
	if root.press != nil {
		t.Fatal("view entered pressed state despite PreventDefault")
	}
}

func TestPreventDefaultOnMouseUpSkipsClick(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})
	clicks := 0
	btn.OnClick(func(*Event) { clicks++ })
	btn.AddEventListener(EventMouseUp, func(e *Event) { e.PreventDefault() })

	root.SetContent(frame)
	root.Process()
	root.mouseDown(10, 10, MouseLeft)
	root.mouseUp(10, 10, MouseLeft)

	if clicks != 0 {
		t.Fatalf("clicks = %d after prevented mouseup", clicks)
	}
}

func TestKeyboardFocusTraversal(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	col := NewLinearLayout(ctx, Vertical)
	a := NewButton(ctx, "A")
	b := NewButton(ctx, "B")
	col.AddView(a)
	col.AddView(b)

	clicks := 0
	a.OnClick(func(*Event) { clicks += 10 })
	b.OnClick(func(*Event) { clicks++ })

	root.SetContent(col)
	root.Process()

	root.keyDown(KeyTab, 0, false, false, false)
	if !a.HasFocus() {
		t.Fatal("first Tab did not focus A")
	}
	if !a.IsFocusVisible() {
		t.Fatal("keyboard focus should be visible")
	}
	root.keyDown(KeyTab, 0, false, false, false)
	if !b.HasFocus() {
		t.Fatal("second Tab did not focus B")
	}
	root.keyDown(KeyEnter, 0, false, false, false)
	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1", clicks)
	}
	root.keyDown(KeyTab, 0, true, false, false)
	if !a.HasFocus() {
		t.Fatal("Shift+Tab did not go back to A")
	}
}

func TestHoverEnterLeave(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	frame := NewFrameLayout(ctx)
	btn := NewButton(ctx, "OK")
	frame.AddView(btn, LayoutParams{Width: 100, Height: 40})

	enter, leave := 0, 0
	btn.OnMouseEnter(func(*Event) { enter++ })
	btn.OnMouseLeave(func(*Event) { leave++ })

	root.SetContent(frame)
	root.Process()

	root.mouseMove(10, 10)
	if enter != 1 || !btn.hovered {
		t.Fatalf("enter = %d, hovered = %v", enter, btn.hovered)
	}
	root.mouseMove(250, 150)
	if leave != 1 || btn.hovered {
		t.Fatalf("leave = %d, hovered = %v", leave, btn.hovered)
	}
}

func TestRemoveEventListener(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	frame := NewFrameLayout(ctx)
	frame.SetClickable(true)
	root.SetContent(frame)
	root.Process()

	calls := 0
	remove := frame.AddEventListener(EventClick, func(*Event) { calls++ })
	frame.PerformClick()
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	remove()
	frame.PerformClick()
	if calls != 1 {
		t.Fatalf("calls after remove = %d, want 1", calls)
	}
}
