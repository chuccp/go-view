package window

import (
	"context"
	"reflect"
	"sync"

	"github.com/chuccp/go-view/view"
)

// Context is the per-Window API object. It is passed to Window.OnCreate and
// stays valid for the Window's lifetime; store it in a field to use it from
// later callbacks, async updates or event handlers.
//
// Context implements view.Context, so it can be passed directly to view
// constructors such as view.NewTextView(ctx, "hi"). It also implements
// context.Context for the current Window generation and view.ViewRef, so
// ctx.FindViewByName[view.TextView]("name") works.
//
// Navigation methods (StartWindow, StartWindowForResult, SetResult, Back)
// operate on the parent-child window tree. A Window opened with
// StartWindowForResult can call SetResult and then Finish; the callback runs
// after the child is destroyed and before the parent resumes.
//
// Native presentation operations (title, size, position, visibility and
// focus) are available through GetWindow.
type Context struct {
	*ApplicationContext

	core     *windowCore
	window   *WindowController
	adapters map[reflect.Type]any
	menu     *ContextMenuDialog

	actionMu sync.Mutex
	actions  map[string]view.ViewAction
}

var (
	_ context.Context           = (*Context)(nil)
	_ view.Context              = (*Context)(nil)
	_ view.ViewRef              = (*Context)(nil)
	_ view.FrameRequester       = (*Context)(nil)
	_ view.OverlayHostProvider  = (*Context)(nil)
	_ view.ClipboardHost        = (*Context)(nil)
	_ view.ContextMenuPresenter = (*Context)(nil)
	_ view.ToastHostProvider    = (*Context)(nil)
	_ view.ViewActionBinder     = (*Context)(nil)
	_ view.ViewActionProvider   = (*Context)(nil)
	_ view.ThemeStyleProvider   = (*Context)(nil)
)

// ThemeStyleName returns the resource Theme Style for the current appearance.
func (c *Context) ThemeStyleName() string {
	if c == nil || c.core == nil {
		return ""
	}
	if c.Theme().Dark {
		return c.core.themeStyleDark
	}
	return c.core.themeStyleLight
}

// Theme returns the Window theme.
func (c *Context) Theme() *view.Theme {
	if c == nil || c.core == nil {
		return view.LightTheme()
	}
	return c.core.themeOrDefault()
}

// Density returns the DPI scale, 1 at 96 DPI.
func (c *Context) Density() float32 {
	if c == nil || c.core == nil {
		return 1
	}
	return c.core.densityOrOne()
}

// Resources returns the loaded resource set, or nil when resources are not
// configured.
func (c *Context) Resources() *view.Resources {
	if c == nil || c.core == nil {
		return nil
	}
	return c.core.resources
}

// Configuration returns a snapshot of the Window environment.
func (c *Context) Configuration() Configuration {
	if c == nil || c.core == nil {
		return Configuration{}
	}
	return c.core.configuration()
}

// WindowSize exposes the current client size in DIPs to resource selection.
func (c *Context) WindowSize() (width, height float32) {
	if c == nil || c.core == nil {
		return 0, 0
	}
	configuration := c.core.configuration()
	return float32(configuration.Width), float32(configuration.Height)
}

// ResourceLocale exposes the current BCP 47 locale to qualified resources.
func (c *Context) ResourceLocale() string {
	if c == nil || c.core == nil {
		return ""
	}
	return c.core.configuration().Locale
}

// ReportPanic forwards a user callback panic to the configured application
// panic handler.
func (c *Context) ReportPanic(recovered any) {
	if c != nil && c.core != nil && c.core.appHost != nil {
		c.core.appHost.reportPanic(recovered)
	}
}
