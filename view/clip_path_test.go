package view

import "testing"

func trianglePath() *Path {
	return NewPath().
		MoveTo(0, 0).
		LineTo(100, 0).
		LineTo(0, 100).
		Close()
}

func TestPathContainsPointAndCloneIsIndependent(t *testing.T) {
	path := trianglePath()
	if !path.ContainsPoint(10, 10) {
		t.Fatal("point inside triangle was not contained")
	}
	if path.ContainsPoint(90, 90) {
		t.Fatal("point outside triangle was contained")
	}
	clone := path.Clone()
	path.LineTo(-20, -20)
	if len(clone.Segments()) != len(trianglePath().Segments()) {
		t.Fatal("mutating source Path changed its clone")
	}
}

func TestClipPathControlsChildHitAndSceneReplay(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 120, nil)
	root := NewFrameLayout(ctx)
	root.SetClipPath(trianglePath())
	child := NewButton(ctx, "child")
	child.SetSize(100, 100)
	root.AddView(child)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	if hit := root.View.HitTestPoint(10, 10); hit != child.View {
		t.Fatalf("inside path hit = %v, want child", hit)
	}
	if hit := root.View.HitTestPoint(90, 90); hit == child.View {
		t.Fatal("outside path hit reached clipped child")
	}
	clipped := false
	for _, call := range canvas.calls {
		if call.op == "clip-path" {
			clipped = true
			break
		}
	}
	if !clipped {
		t.Fatalf("path clip missing from scene replay: %#v", canvas.calls)
	}
}
