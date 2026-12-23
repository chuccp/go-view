package view

import "testing"

type windowControlsTestContext struct {
	*testContext
	minimized int
	toggles   int
	closed    int
	state     WindowButtonState
}

func (c *windowControlsTestContext) MinimizeWindow() { c.minimized++ }
func (c *windowControlsTestContext) ToggleWindowMaximize() {
	c.toggles++
	if c.state == WindowButtonMaximized {
		c.state = WindowButtonNormal
	} else {
		c.state = WindowButtonMaximized
	}
}
func (c *windowControlsTestContext) CloseWindow() { c.closed++ }
func (c *windowControlsTestContext) WindowButtonState() WindowButtonState {
	return c.state
}

func TestWindowControlsActionsAndVisibility(t *testing.T) {
	ctx := &windowControlsTestContext{testContext: &testContext{}}
	root, canvas := newTestRoot(ctx, 200, 40)
	controls := NewWindowControls(ctx)
	root.SetContent(controls)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	if !controls.minimize.PerformClick() {
		t.Fatal("minimize click failed")
	}
	if !controls.maximize.PerformClick() {
		t.Fatal("maximize click failed")
	}
	if !controls.close.PerformClick() {
		t.Fatal("close click failed")
	}
	if ctx.minimized != 1 || ctx.toggles != 1 || ctx.closed != 1 {
		t.Fatalf("actions = %d/%d/%d", ctx.minimized, ctx.toggles, ctx.closed)
	}
	if ctx.state != WindowButtonMaximized {
		t.Fatalf("state = %v", ctx.state)
	}

	controls.SetButtons(false, true, false)
	if controls.minimize.GetVisibility() != Gone || controls.close.GetVisibility() != Gone {
		t.Fatal("SetButtons did not hide controls")
	}
	if controls.maximize.GetVisibility() != Visible {
		t.Fatal("SetButtons hid the maximize button")
	}
	controls.SetButtonSize(30, 24)
	if controls.maximize.View.lp.Width != 30 || controls.maximize.View.lp.Height != 24 {
		t.Fatalf("button size = %v/%v", controls.maximize.View.lp.Width, controls.maximize.View.lp.Height)
	}
	controls.SetLabels("Min", "Max", "Close")
	if controls.maximize.Tooltip() != "Max" || controls.close.Tooltip() != "Close" {
		t.Fatal("labels were not applied")
	}
	host.Paint(canvas)
}
