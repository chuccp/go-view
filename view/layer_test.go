package view

import "testing"

type countingDrawable struct {
	draws int
	width float32
}

func (d *countingDrawable) DrawContent(_ *View, c Canvas, bounds Rect) {
	d.draws++
	c.DrawRect(Rect{Right: d.width, Bottom: bounds.Height()}, Paint{Color: RGB(10, 20, 30)})
}

func (d *countingDrawable) MeasureContent(_ *View, _ Canvas, _, _ MeasureSpec) Size {
	return Size{Width: d.width, Height: 20}
}

func TestSceneSubtreeReuseUntilDescendantInvalidates(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	parent := NewFrameLayout(ctx)
	drawable := &countingDrawable{width: 80}
	child := NewCustomView(ctx, drawable)
	child.SetSize(80, 20)
	parent.AddView(child)
	root.SetContent(parent)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	if drawable.draws != 1 {
		t.Fatalf("initial draws = %d, want 1", drawable.draws)
	}
	host.Paint(canvas)
	if drawable.draws != 1 {
		t.Fatalf("cached paints redrew subtree: draws = %d", drawable.draws)
	}

	child.Invalidate()
	host.Paint(canvas)
	if drawable.draws != 2 {
		t.Fatalf("descendant invalidate draws = %d, want 2", drawable.draws)
	}
}

func TestNodeDisplayListReusesUnchangedView(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	parent := NewFrameLayout(ctx)
	drawable := &countingDrawable{width: 60}
	parent.AddView(NewCustomView(ctx, drawable))
	root.SetContent(parent)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.Paint(canvas)
	if drawable.draws != 1 {
		t.Fatalf("unchanged node draws = %d, want 1", drawable.draws)
	}
	child := parent.GetChildAt(0)
	child.Invalidate()
	host.Paint(canvas)
	if drawable.draws != 2 {
		t.Fatalf("invalidated node draws = %d, want 2", drawable.draws)
	}
}

func TestSceneSnapshotSharesCleanSibling(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	parent := NewFrameLayout(ctx)
	firstDrawable := &countingDrawable{width: 80}
	secondDrawable := &countingDrawable{width: 40}
	first := NewCustomView(ctx, firstDrawable)
	first.SetSize(80, 20)
	second := NewCustomView(ctx, secondDrawable)
	second.SetSize(40, 20)
	parent.AddView(first)
	parent.AddView(second)
	root.SetContent(parent)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	oldParent := parent.sceneNode.snapshot
	if oldParent == nil || len(oldParent.children) != 2 {
		t.Fatalf("parent snapshot = %#v", oldParent)
	}
	cleanSibling := oldParent.children[1].node
	first.Invalidate()
	host.Paint(canvas)
	newParent := parent.sceneNode.snapshot
	if newParent == nil || newParent == oldParent {
		t.Fatal("dirty child did not produce a new parent composition")
	}
	if newParent.children[1].node != cleanSibling {
		t.Fatal("clean sibling snapshot was not shared")
	}
	if firstDrawable.draws != 2 || secondDrawable.draws != 1 {
		t.Fatalf("draw calls first=%d second=%d", firstDrawable.draws, secondDrawable.draws)
	}
}
