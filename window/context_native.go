package window

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

var _ view.NativeViewHostProvider = (*Context)(nil)

// Announce sends a live accessibility announcement.
func (c *Context) Announce(text string, priority view.AccessibilityAnnouncementPriority) bool {
	if c == nil || c.core == nil || c.core.appHost == nil || c.core.appHost.closing || text == "" {
		return false
	}
	announcer, ok := c.core.appHost.platform.(system.AccessibilityAnnouncer)
	if !ok {
		return false
	}
	return announcer.Announce(text, priority)
}

// NativeViewHost returns the platform native-view capability for this Window.
// WebView and other native subviews use the returned host; Context does not
// expose attach/update/detach/ready as separate methods.
func (c *Context) NativeViewHost() view.NativeViewHost {
	if c == nil || c.core == nil {
		return nil
	}
	return nativeViewHost{ctx: c}
}
