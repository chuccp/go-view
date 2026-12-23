package window

import "github.com/chuccp/go-view/internal/system"

// RequestFrame enables native display frames while visual state needs them.
// It does not accept a callback; components advance their own state when the
// frame host runs.
func (c *Context) RequestFrame() bool {
	if c == nil || c.core == nil || c.core.destroyed || c.core.native == nil {
		return false
	}
	if _, ok := c.core.native.(system.AnimationDriver); !ok {
		return false
	}
	c.core.setAnimationActive(true)
	c.core.wake()
	return true
}

// IsUIThread reports whether the caller is on the UI thread.
func (c *Context) IsUIThread() bool {
	if c == nil || c.core == nil {
		return true
	}
	return c.core.isUIThread()
}
