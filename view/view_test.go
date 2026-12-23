package view

import (
	"fmt"
	"testing"
)

func TestIDIsStable(t *testing.T) {
	a := ID("save")
	b := ID("save")
	c := ID("cancel")
	if a == NoID || b == NoID {
		t.Fatal("ID returned NoID")
	}
	if a != b {
		t.Fatalf("same name gave different ids: %d, %d", a, b)
	}
	if a == c {
		t.Fatalf("different names collided: %d", a)
	}
	if GenerateViewID() == NoID {
		t.Fatal("GenerateViewID returned NoID")
	}
}

func TestRetainedTreeAndLayout(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)

	col := NewLinearLayout(ctx, Vertical)
	col.SetPadding(10, 10, 10, 10)
	col.SetGap(6)

	title := NewTextView(ctx, "Hello")
	btn := NewButton(ctx, "OK")
	col.AddView(title)
	col.AddView(btn)

	root.SetContent(col)
	root.Process()

	if !near(col.GetWidth(), 300) || !near(col.GetHeight(), 200) {
		t.Fatalf("root size = %v x %v, want 300 x 200", col.GetWidth(), col.GetHeight())
	}
	if !near(title.bounds.Left, 0) || !near(title.bounds.Top, 0) {
		t.Fatalf("title bounds = %+v", title.bounds)
	}
	if !near(btn.bounds.Top, title.GetHeight()+6) {
		t.Fatalf("button top = %v, want %v", btn.bounds.Top, title.GetHeight()+6)
	}
	if title.absoluteBounds().Left != 10 || title.absoluteBounds().Top != 10 {
		t.Fatalf("title absolute = %+v", title.absoluteBounds())
	}
	if root.queue.Pending() != 0 {
		t.Fatalf("pending refresh after process = %v", root.queue.Pending())
	}
	if len(canvas.calls) == 0 {
		t.Fatal("nothing was drawn")
	}
}

func TestLinearLayoutWeight(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)

	col := NewLinearLayout(ctx, Vertical)
	a := NewTextView(ctx, "fixed")
	a.SetHeight(20)
	b := NewTextView(ctx, "weighted")
	col.AddView(a)
	col.AddView(b, LayoutParams{Weight: 1})
	root.SetContent(col)
	root.Process()

	if !near(a.GetHeight(), 20) {
		t.Fatalf("fixed height = %v", a.GetHeight())
	}
	if !near(b.GetHeight(), 80) {
		t.Fatalf("weighted height = %v, want 80", b.GetHeight())
	}
	if !near(b.bounds.Top, 20) {
		t.Fatalf("weighted top = %v, want 20", b.bounds.Top)
	}
}

func TestMatchParentChild(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)

	col := NewLinearLayout(ctx, Vertical)
	child := NewTextView(ctx, "x")
	child.SetWidth(MatchParent)
	col.AddView(child)
	root.SetContent(col)
	root.Process()

	if !near(child.GetWidth(), 200) {
		t.Fatalf("match-parent width = %v, want 200", child.GetWidth())
	}
}

func TestClickUpdatesText(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	col := NewLinearLayout(ctx, Vertical)
	col.SetPadding(10, 10, 10, 10)
	label := NewTextView(ctx, "0")
	btn := NewButton(ctx, "+1")
	col.AddView(label)
	col.AddView(btn)

	clicks := 0
	btn.OnClick(func(*Event) {
		clicks++
		label.SetText(fmt.Sprintf("%d", clicks))
	})

	root.SetContent(col)
	root.Process()

	b := btn.absoluteBounds()
	root.mouseDown(b.Left+2, b.Top+2, MouseLeft)
	root.mouseUp(b.Left+2, b.Top+2, MouseLeft)

	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1", clicks)
	}
	if label.GetText() != "1" {
		t.Fatalf("label = %q, want 1", label.GetText())
	}
	if got := root.queue.Pending(); got != RefreshLayout|RefreshDraw {
		t.Fatalf("pending = %v, want frame state commit", got)
	}
	root.Process()
	if root.queue.Pending() != 0 {
		t.Fatalf("pending after process = %v", root.queue.Pending())
	}
	if label.GetHeight() <= 0 {
		t.Fatal("label was not laid out")
	}
}

func TestFrameLayoutGravity(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)

	frame := NewFrameLayout(ctx)
	child := NewTextView(ctx, "x")
	frame.AddView(child, LayoutParams{Width: 50, Height: 20, Gravity: GravityCenter})
	root.SetContent(frame)
	root.Process()

	if !near(child.bounds.Left, 75) || !near(child.bounds.Top, 40) {
		t.Fatalf("centered bounds = %+v, want left 75 top 40", child.bounds)
	}
}

func TestGoneAndInvisible(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 200)

	col := NewLinearLayout(ctx, Vertical)
	col.SetGap(4)
	a := NewTextView(ctx, "a")
	b := NewTextView(ctx, "b")
	c := NewTextView(ctx, "c")
	b.SetVisibility(Gone)
	c.SetVisibility(Invisible)
	col.AddView(a)
	col.AddView(b)
	col.AddView(c)
	root.SetContent(col)
	root.Process()

	if b.GetHeight() != 0 || b.GetWidth() != 0 {
		t.Fatalf("gone child measured %v x %v", b.GetWidth(), b.GetHeight())
	}
	if !near(c.bounds.Top, a.GetHeight()+4) {
		t.Fatalf("invisible child should keep its space, top = %v", c.bounds.Top)
	}
	if root.hitTest(c.absoluteBounds().Left+1, c.absoluteBounds().Top+1) == c.View {
		t.Fatal("invisible child was hit-tested")
	}
}

func TestSetWindowDrag(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 80)
	titleBar := NewFrameLayout(ctx)
	titleBar.SetWindowDrag(true)
	titleBar.AddView(NewTextView(ctx, "title"))
	button := NewButton(ctx, "x")
	titleBar.AddView(button, LayoutParams{Width: 30, Height: 30, Margins: Insets{Left: 100}})
	root.SetContent(titleBar)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	host.MouseDown(90, 20, MouseLeft)
	if ctx.dragCount != 1 {
		t.Fatalf("title bar press drag count = %d", ctx.dragCount)
	}
	host.MouseUp(90, 20, MouseLeft)

	host.MouseDown(110, 20, MouseLeft)
	if ctx.dragCount != 1 {
		t.Fatalf("button press started a drag: count = %d", ctx.dragCount)
	}
	host.MouseUp(110, 20, MouseLeft)
}

func TestViewRefAcceptsWidgets(t *testing.T) {
	ctx := &testContext{}
	var refs = []ViewRef{
		NewTextView(ctx, "a"),
		NewButton(ctx, "b"),
		NewLinearLayout(ctx, Vertical),
		NewFrameLayout(ctx),
	}
	for i, ref := range refs {
		if ref.BaseView() == nil {
			t.Fatalf("ref %d has nil base", i)
		}
	}
}
