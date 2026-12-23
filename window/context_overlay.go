package window

import "github.com/chuccp/go-view/view"

// OverlayHost exposes the low-level overlay stack used by view.Overlay.
func (c *Context) OverlayHost() view.OverlayHost {
	if c == nil || c.core == nil || c.core.host == nil {
		return nil
	}
	return c.core.host
}

// ToastHost exposes the low-level transient layer used by view.Toast.
func (c *Context) ToastHost() view.ToastHost {
	if c == nil || c.core == nil || c.core.host == nil {
		return nil
	}
	return c.core.host
}
