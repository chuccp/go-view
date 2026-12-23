package view

import "testing"

func TestViewHostTransparentBackgroundSkipsRootFill(t *testing.T) {
	ctx := &testContext{}
	full := Rect{Right: 120, Bottom: 80}
	background := ctx.Theme().Background

	for _, transparent := range []bool{false, true} {
		host := NewViewHost(ctx, full.Right, full.Bottom, nil)
		host.SetBackgroundTransparent(transparent)
		host.SetContentView(NewTextView(ctx, "pet"))

		canvas := &fakeCanvas{}
		host.Paint(canvas)

		found := false
		for _, call := range canvas.calls {
			if call.op == "rect" && call.rect == full && call.paint.Color == background {
				found = true
				break
			}
		}
		if found == transparent {
			t.Fatalf("transparent=%v: root background fill found=%v", transparent, found)
		}
	}
}
