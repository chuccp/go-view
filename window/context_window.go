package window

import (
	"github.com/chuccp/go-view/view"
)

var _ view.WindowHostProvider = (*Context)(nil)

// Window returns the application Window object that owns this Context. It is
// the page/controller type passed to the Window factory; use GetWindow for
// native window presentation.
func (c *Context) Window() Window {
	if c == nil || c.core == nil {
		return nil
	}
	return c.core.outer
}

// GetWindow returns the controller for this window's native presentation.
// Use it for title, size, position, visibility and focus. Window lifecycle,
// navigation and content remain on Context.
func (c *Context) GetWindow() *WindowController {
	if c == nil || c.core == nil {
		return nil
	}
	if c.window == nil {
		c.window = &WindowController{core: c.core}
		c.window.events.setPanicHandler(func(recovered any) {
			if c.core != nil && c.core.appHost != nil {
				c.core.appHost.reportPanic(recovered)
			}
		})
		c.window.installStateObserver()
	}
	return c.window
}

// Intent returns the Intent that created this Window, or nil for the root.
// Child results are delivered through StartWindowForResult.
func (c *Context) Intent() *Intent {
	if c == nil || c.core == nil {
		return nil
	}
	return c.core.intent
}

// Lifecycle exposes the Window's lifecycle state and observer registry.
func (c *Context) Lifecycle() *Lifecycle {
	if c == nil || c.core == nil {
		return nil
	}
	return c.core.life
}

// Quit stops the application message loop that owns ctx.
func Quit(ctx *Context) {
	if ctx == nil || ctx.core == nil || ctx.core.appHost == nil {
		return
	}
	ctx.core.appHost.quit()
}

// WindowHost returns the native window capabilities used internally by views.
// Applications should use GetWindow for window operations.
func (c *Context) WindowHost() view.WindowHost {
	if c == nil || c.core == nil {
		return nil
	}
	return windowCapabilityHost{ctx: c}
}
