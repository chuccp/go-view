package view

// CursorShape selects the mouse cursor shown over a view.
type CursorShape uint8

const (
	// CursorDefault is the platform arrow.
	CursorDefault CursorShape = iota
	// CursorPointer is the link/click hand.
	CursorPointer
	// CursorText is the I-beam used over editable text.
	CursorText
	CursorCrosshair
	CursorMove
	CursorNotAllowed
	CursorResizeNS
	CursorResizeEW
	CursorResizeNWSE
	CursorResizeNESW
	CursorWait
	CursorHelp
)

// CursorHost is implemented by WindowHost to change the native cursor.
// ViewHost uses it when the pointer enters a view with a cursor.
type CursorHost interface {
	SetCursor(shape CursorShape)
}

// CursorProvider is optionally implemented by a widget's content to choose a
// cursor from the pointer position. x and y are local content coordinates,
// after padding. Returning CursorDefault lets an ancestor decide.
type CursorProvider interface {
	CursorAt(v *View, x, y float32) CursorShape
}

// SetCursor makes shape the cursor while the pointer is over v and no
// descendant view overrides it. CursorDefault explicitly forces the arrow on
// v and its subtree.
func (v *View) SetCursor(shape CursorShape) *View {
	if v == nil {
		return nil
	}
	v.cursor = shape
	v.cursorSet = true
	if v.root != nil {
		v.root.refreshCursor()
	}
	return v
}

// ClearCursor stops setting a cursor on v, letting its ancestors decide.
func (v *View) ClearCursor() *View {
	if v == nil {
		return nil
	}
	v.cursorSet = false
	v.cursor = CursorDefault
	if v.root != nil {
		v.root.refreshCursor()
	}
	return v
}

// Cursor returns the cursor explicitly set on v.
func (v *View) Cursor() CursorShape {
	if v == nil {
		return CursorDefault
	}
	return v.cursor
}

func cursorForView(v *View, x, y float32) CursorShape {
	for n := v; n != nil; n = n.parentView() {
		if n.cursorSet {
			return n.cursor
		}
		if provider, ok := n.content.(CursorProvider); ok {
			b := n.absoluteBounds()
			if shape := provider.CursorAt(n, x-b.Left-n.padding.Left, y-b.Top-n.padding.Top); shape != CursorDefault {
				return shape
			}
		}
	}
	return CursorDefault
}

// refreshCursor re-evaluates the cursor at the last pointer position. Views
// call it when SetCursor changes while the pointer is already inside them.
func (r *viewRoot) refreshCursor() {
	if r == nil || !r.active {
		return
	}
	if !r.mouseInside {
		r.setCursor(CursorDefault)
		return
	}
	var target *View
	if r.press != nil {
		target = r.press
	} else {
		target = r.hitTest(r.mouseX, r.mouseY)
	}
	if target == nil {
		r.setCursor(CursorDefault)
		return
	}
	r.setCursor(cursorForView(target, r.mouseX, r.mouseY))
}

func (r *viewRoot) setCursor(shape CursorShape) {
	if r == nil {
		return
	}
	if r.cursorKnown && r.cursor == shape {
		return
	}
	r.cursor = shape
	r.cursorKnown = true
	if host := cursorHostOf(r.ctx); host != nil {
		host.SetCursor(shape)
	}
}

func (r *viewRoot) updateCursor(x, y float32) {
	if r == nil {
		return
	}
	target := r.hitTest(x, y)
	if target == nil {
		r.setCursor(CursorDefault)
		return
	}
	r.setCursor(cursorForView(target, x, y))
}
