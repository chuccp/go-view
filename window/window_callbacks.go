package window

func (c *windowCore) handleVisible(visible bool) {
	if c == nil || c.destroyed || c.visible == visible {
		return
	}
	wasActive := c.active
	c.visible = visible
	if visible {
		if c.life.State() == StateCreated {
			c.start()
		}
		if !c.destroyed && c.visible {
			c.emitWindowEvent(WindowEventShown, nil)
		}
		return
	}
	state := c.life.State()
	if state == StateActive || state == StateShown {
		c.stop()
	}
	if !c.destroyed {
		if wasActive {
			c.emitWindowEvent(WindowEventBlurred, nil)
		}
		c.emitWindowEvent(WindowEventHidden, nil)
	}
}

func (c *windowCore) handleActivate(active bool) {
	if c == nil || c.destroyed || c.active == active {
		return
	}
	c.active = active
	if c.appHost != nil {
		if active {
			c.appHost.setActive(c)
		} else if c.appHost.active == c {
			c.appHost.active = nil
		}
	}
	if c.visible {
		switch c.life.State() {
		case StateCreated:
			if active {
				c.start()
			}
		case StateShown:
			if active && c.holdResume == 0 {
				c.resume()
			}
		case StateActive:
			if !active {
				c.pause()
			}
		}
	}
	if c.destroyed {
		return
	}
	if active {
		c.emitWindowEvent(WindowEventFocused, nil)
	} else {
		c.emitWindowEvent(WindowEventBlurred, nil)
	}
}

func (c *windowCore) handleResize(width, height, density float32) {
	if c == nil || c.destroyed {
		return
	}
	oldWidth, oldHeight, oldDensity := c.width, c.height, c.density
	if density > 0 {
		c.density = density
	}
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	if oldWidth == width && oldHeight == height && oldDensity == c.density {
		return
	}
	c.width, c.height = width, height
	if c.host != nil {
		c.host.Resize(width, height)
	}
	if oldDensity != c.density {
		// Text metrics are measured in DIPs but depend on the density scale.
		if c.host != nil {
			c.host.RequestLayout()
		}
	}
	// Resizing exposes pixels that are not covered by the previous dirty
	// region. Request a full native repaint after the host has marked its root
	// fully dirty, otherwise Direct2D/GDI can leave new client area black.
	if c.native != nil {
		c.native.Invalidate()
	}
	c.notifyConfiguration(false)
	c.emitWindowEvent(WindowEventResized, func(event *WindowEvent) {
		event.PreviousWidth = int(oldWidth + 0.5)
		event.PreviousHeight = int(oldHeight + 0.5)
	})
}

// Moved records a native outer-window position change.
func (c *windowCore) Moved(x, y int) {
	if c == nil || c.destroyed {
		return
	}
	oldX, oldY := c.x, c.y
	known := c.positionKnown
	c.x, c.y = x, y
	c.positionKnown = true
	if known && oldX == x && oldY == y {
		return
	}
	c.emitWindowEvent(WindowEventMoved, func(event *WindowEvent) {
		event.PreviousX = oldX
		event.PreviousY = oldY
	})
}

func (c *windowCore) applyMetrics(width, height, density float32) {
	if c == nil {
		return
	}
	if width <= 0 || height <= 0 {
		width, height = c.width, c.height
	}
	c.handleResize(width, height, density)
}

func (c *windowCore) handleNativeDestroyed() {
	if c == nil {
		return
	}
	c.native = nil
	c.wakeMu.Lock()
	c.wakeFn = nil
	c.wakeMu.Unlock()
	if !c.destroyed {
		c.finishing = true
		c.closeNow()
	}
}

func (c *windowCore) handleCloseRequested() bool {
	if c == nil || c.destroyed {
		return false
	}
	if c.finishing {
		return true
	}
	event := c.emitWindowEvent(WindowEventCloseRequested, nil)
	if event != nil && event.DefaultPrevented() {
		return false
	}
	if requester, ok := c.outer.(CloseRequester); ok {
		if !requester.OnCloseRequested() {
			return false
		}
	}
	c.finish()
	return true
}

func (c *windowCore) handleBackPressed() {
	if c == nil || c.destroyed {
		return
	}
	handled := false
	if h, ok := c.outer.(BackListener); ok {
		handled = h.OnBackPressed()
	}
	if handled || c.destroyed || c.finishing {
		return
	}
	if !c.rootFlag {
		c.finish()
	}
}
