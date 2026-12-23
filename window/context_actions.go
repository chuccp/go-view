package window

import (
	"errors"
	"strings"

	"github.com/chuccp/go-view/view"
)

// BindViewAction registers a Window-scoped action for XML events and
// ViewConfig.Events.
func (c *Context) BindViewAction(id string, action view.ViewAction) error {
	if c == nil {
		return errors.New("goview: nil context")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("goview: view action id is empty")
	}
	if action == nil {
		return errors.New("goview: view action is nil")
	}
	c.actionMu.Lock()
	defer c.actionMu.Unlock()
	if c.actions == nil {
		c.actions = make(map[string]view.ViewAction)
	}
	if _, exists := c.actions[id]; exists {
		return errors.New("goview: view action " + id + " is already registered")
	}
	c.actions[id] = action
	return nil
}

// ResolveViewAction resolves a registered Window-scoped action.
func (c *Context) ResolveViewAction(id string) (view.ViewAction, bool) {
	if c == nil {
		return nil, false
	}
	c.actionMu.Lock()
	action, ok := c.actions[id]
	c.actionMu.Unlock()
	return action, ok
}

func (c *Context) releaseViewActions() {
	if c == nil {
		return
	}
	c.actionMu.Lock()
	clear(c.actions)
	c.actionMu.Unlock()
}
