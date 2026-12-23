package view

import "testing"

func TestViewColorAndSizeChangeOnlyStateBeforeFrame(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 240, 120, nil)
	root := NewFrameLayout(ctx)
	target := NewView(ctx)
	target.SetSize(80, 40)
	target.SetBackgroundColor(RGB(10, 20, 30))
	root.AddView(target)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	oldWidth, oldHeight := target.measuredW, target.measuredH
	target.SetSize(120, 60)
	target.SetBackgroundColor(RGB(200, 30, 40))
	if target.lp.Width != 120 || target.lp.Height != 60 ||
		target.bg != RGB(200, 30, 40) {
		t.Fatal("setters did not update View state")
	}
	if target.measuredW != oldWidth || target.measuredH != oldHeight {
		t.Fatal("SetSize changed measured UI before frame")
	}

	host.Paint(&fakeCanvas{})
	if target.measuredW != 120 || target.measuredH != 60 {
		t.Fatalf("committed size = %vx%v", target.measuredW, target.measuredH)
	}
	if got := target.resolvedFill(); got != RGB(200, 30, 40) {
		t.Fatalf("committed fill = %v", got)
	}
}

func TestViewVisibilityAndEnabledWaitForFrame(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 160, 80, nil)
	target := NewButton(ctx, "button")
	host.SetContentView(target)
	host.Paint(&fakeCanvas{})

	target.SetEnabled(false)
	target.SetVisibility(Gone)
	if target.enabled || target.visibility != Gone {
		t.Fatal("state fields were not updated")
	}
	if target.measuredW <= 0 {
		t.Fatal("visibility changed measured UI before frame")
	}
	host.Paint(&fakeCanvas{})
	if target.measuredW != 0 || target.measuredH != 0 {
		t.Fatalf("committed hidden size = %vx%v", target.measuredW, target.measuredH)
	}
}
