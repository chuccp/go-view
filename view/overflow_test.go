package view

import "testing"

func TestOverflowVisibleAllowsHitTestingOutsideParentBounds(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	parent := NewFrameLayout(ctx)
	parent.SetSize(100, 80)
	child := fixedMeasureView(ctx, 30, 20)
	parent.AddView(child, LayoutParams{
		Width: 30, Height: 20,
		Margins: Insets{Left: 120, Top: 20},
	})
	root.AddView(parent.View, LayoutParams{Width: 100, Height: 80})
	host.SetContentView(root)

	host.Paint(&fakeCanvas{})
	if hit := root.View.HitTestPoint(140, 25); hit == child {
		t.Fatal("hidden overflow allowed a hit outside the parent")
	}

	parent.SetOverflow(OverflowVisible)
	host.Paint(&fakeCanvas{})
	if hit := root.View.HitTestPoint(140, 25); hit != child {
		t.Fatalf("visible overflow hit = %v, want child", hit)
	}
}

func TestOverflowAxesAreIndependentInSceneSnapshot(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	parent := NewFrameLayout(ctx)
	parent.SetSize(60, 40)
	parent.SetOverflowAxes(OverflowVisible, OverflowHidden)
	child := NewView(ctx)
	child.SetSize(80, 50)
	parent.AddView(child)
	host.SetContentView(parent)
	host.Paint(&fakeCanvas{})

	snapshot := host.LastFrameScene()
	if snapshot == nil {
		t.Fatal("frame scene was not published")
	}
	scene := snapshot.snapshot.content
	if scene == nil || len(scene.children) != 1 ||
		scene.children[0].clipX || !scene.children[0].clipY {
		t.Fatalf("overflow snapshot = %#v", scene)
	}
}
