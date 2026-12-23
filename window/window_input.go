package window

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (c *windowCore) paint(canvas view.Canvas) {
	if c == nil || c.destroyed || c.host == nil {
		return
	}
	c.flushUIState()
	c.host.Paint(canvas)
	c.finishPaint()
}

func (c *windowCore) finishPaint() {
	if c.host.PendingRefresh() && c.native != nil {
		if _, ok := c.native.(system.AnimationDriver); ok {
			c.setAnimationActive(true)
		} else {
			c.native.Invalidate()
		}
	} else if c.native != nil && !c.host.NeedsFrame() {
		c.setAnimationActive(false)
	}
}

func (c *windowCore) canInput() bool {
	return c != nil && !c.destroyed && c.life.State() == StateActive
}

func (c *windowCore) mouseMove(x, y float32) {
	if c.canInput() {
		c.host.MouseMove(x, y)
	}
}

func (c *windowCore) mouseLeave() {
	if c == nil || c.destroyed {
		return
	}
	if state := c.life.State(); state == StateShown || state == StateActive {
		c.host.MouseLeave()
	}
}

func (c *windowCore) mouseDown(x, y float32, button view.MouseButton) {
	if c.canInput() {
		c.host.MouseDown(x, y, button)
	}
}

func (c *windowCore) mouseUp(x, y float32, button view.MouseButton) {
	if c.canInput() {
		c.host.MouseUp(x, y, button)
	}
}

func (c *windowCore) mouseWheel(x, y, dx, dy float32) {
	if c.canInput() {
		c.host.MouseWheel(x, y, dx, dy)
	}
}

func (c *windowCore) textInput(r rune) {
	if c.canInput() {
		c.host.TextInput(r)
	}
}

func (c *windowCore) keyDown(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	if c.canInput() {
		c.host.KeyDown(code, r, shift, ctrl, alt)
	}
}

func (c *windowCore) keyUp(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	if c.canInput() {
		c.host.KeyUp(code, r, shift, ctrl, alt)
	}
}
