package window

type presentationAction uint8

const (
	presentationNone presentationAction = iota
	presentationShow
	presentationHide
	presentationFocus
	presentationClose
)

func (c *windowCore) requestPresentation(action presentationAction) {
	if c == nil || c.destroyed || action == presentationNone || !c.isUIThread() {
		return
	}
	if !c.inCreate && c.transitionDepth == 0 {
		c.applyPresentation(action)
		return
	}
	c.presentationMu.Lock()
	c.presentation = action
	c.presentPending = true
	c.presentationMu.Unlock()
	c.requestCommit()
}

func (c *windowCore) applyPresentation(action presentationAction) {
	switch action {
	case presentationShow:
		if c.visible {
			c.focusAndActivate()
			return
		}
		c.show()
	case presentationHide:
		c.hide()
	case presentationFocus:
		if !c.visible {
			c.show()
			return
		}
		c.focusAndActivate()
	case presentationClose:
		c.handleCloseRequested()
	}
}

func (c *windowCore) takePresentation() presentationAction {
	if c == nil {
		return presentationNone
	}
	c.presentationMu.Lock()
	defer c.presentationMu.Unlock()
	if !c.presentPending {
		return presentationNone
	}
	action := c.presentation
	c.presentation = presentationNone
	c.presentPending = false
	return action
}
