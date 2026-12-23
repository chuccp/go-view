package window

import (
	"fmt"

	"github.com/chuccp/go-view/view"
)

// SetContentView replaces the Window content root.
func (c *Context) SetContentView(v view.ViewRef) {
	if c == nil || c.core == nil {
		return
	}
	c.core.setContentView(v)
}

// GetContentViewLayout returns the existing content root when present.
// Otherwise it inflates the first available layout name, installs it as the
// Window content and returns its root View. With no name or an empty name it
// installs and returns an empty FrameLayout. It panics on resource/configuration
// errors; use InflateLayout when an error return is required.
func (c *Context) GetContentViewLayout(names ...string) *view.View {
	if existing := c.BaseView(); existing != nil {
		return existing
	}
	if len(names) == 0 || names[0] == "" {
		root := view.NewFrameLayout(c)
		c.SetContentView(root)
		return root.View
	}
	var lastErr error
	for _, name := range names {
		if name == "" {
			continue
		}
		root, err := c.InflateLayout(name)
		if err != nil {
			lastErr = err
			continue
		}
		key, keyErr := c.core.resources.LayoutConfigurationKey(c, name)
		if keyErr != nil {
			lastErr = keyErr
			continue
		}
		c.core.setContentViewWithLayout(root, name, key)
		return root
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("goview: content layout name is required")
	}
	panic(lastErr)
}

// InflateLayout builds a fresh view tree from the configured resources. It is
// not attached until SetContentView.
func (c *Context) InflateLayout(name string) (*view.View, error) {
	if c == nil || c.core == nil {
		return nil, errNoResources
	}
	return c.core.inflateLayout(name)
}

// BaseView implements view.ViewRef, returning the content root.
func (c *Context) BaseView() *view.View {
	if c == nil || c.core == nil {
		return nil
	}
	if c.core.content != nil {
		return c.core.content.BaseView()
	}
	if c.core.host == nil {
		return nil
	}
	return c.core.host.Content()
}

// FindViewById finds the named view in the Window content as *T.
func (c *Context) FindViewById[T any](id string) (*T, bool) {
	if c == nil {
		return nil, false
	}
	return c.BaseView().FindViewById[T](id)
}

// FindViewByName finds a named view in the Window content and returns its
// concrete widget as *T.
func (c *Context) FindViewByName[T any](names ...string) (*T, bool) {
	if c == nil {
		return nil, false
	}
	return c.BaseView().FindViewByName[T](names...)
}

// FindViewsByName returns every named view in the Window content as *T.
func (c *Context) FindViewsByName[T any](names ...string) []*T {
	if c == nil {
		return nil
	}
	return c.BaseView().FindViewsByName[T](names...)
}

// FindViewByTag finds the first view in the Window content with the element
// tag, such as "TextView" or a custom "div", as *T.
func (c *Context) FindViewByTag[T any](tag string) (*T, bool) {
	if c == nil {
		return nil, false
	}
	return c.BaseView().FindViewByTag[T](tag)
}

// FindViewsByTag returns every view in the Window content with the element tag
// as *T.
func (c *Context) FindViewsByTag[T any](tag string) []*T {
	if c == nil {
		return nil
	}
	return c.BaseView().FindViewsByTag[T](tag)
}
