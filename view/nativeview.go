package view

// NativeViewProps contains renderer-specific properties and commands.
type NativeViewProps map[string]any

// NativeViewHost owns the platform-side native subview operations. Context
// exposes it through NativeViewHostProvider rather than implementing these
// low-level methods directly.
type NativeViewHost interface {
	AttachNativeView(id uint64, kind string, props NativeViewProps) bool
	UpdateNativeView(id uint64, kind string, props NativeViewProps, rect Rect, visible bool) bool
	DetachNativeView(id uint64)
	NativeViewReady(id uint64) bool
}

// NativeViewHostProvider is optionally implemented by a View Context.
type NativeViewHostProvider interface {
	NativeViewHost() NativeViewHost
}

// NativeViewBase provides lifecycle/frame plumbing for embedded native
// controls such as WebView.
type NativeViewBase struct {
	*View
	kind          string
	nativeID      uint64
	props         NativeViewProps
	revision      uint64
	attached      bool
	windowVisible bool
}

// syncNativeFrameDescendants repositions native child windows after layout.
// Descendants of a scrolling container can move without their own bounds
// changing; native surfaces must still follow the new window coordinates and
// their clipped visible rectangle. SurfaceView also uses this pass to refresh
// the ordinary controls that are painted above it.
func syncNativeFrameDescendants(root *View) {
	if root == nil {
		return
	}
	var walk func(*View)
	walk = func(node *View) {
		for _, child := range node.children {
			if child == nil {
				continue
			}
			if syncer, ok := child.content.(interface{ syncFrame() }); ok {
				syncer.syncFrame()
			}
			walk(child)
		}
	}
	walk(root)
}

func (*NativeViewBase) isNativeSurfaceContent() {}

func hasNativeSurfaceContent(content any) bool {
	_, ok := content.(interface{ isNativeSurfaceContent() })
	return ok
}

type frameSynchronizer interface {
	syncFrame()
}

// BaseView returns the underlying View.
func (n *NativeViewBase) BaseView() *View { return n.View }

// Attached reports whether a platform native surface is currently hosting
// this view. Unsupported platforms show the Canvas placeholder instead.
func (n *NativeViewBase) Attached() bool {
	return n != nil && n.attached
}

// Ready reports whether the native surface has finished asynchronous setup.
// It is true immediately on platforms that attach synchronously.
func (n *NativeViewBase) Ready() bool {
	if n == nil || !n.attached {
		return false
	}
	if host := n.nativeHost(); host != nil {
		return host.NativeViewReady(n.nativeID)
	}
	return true
}

func (n *NativeViewBase) nativeHost() NativeViewHost {
	if n == nil || n.ctx == nil {
		return nil
	}
	provider, _ := n.ctx.(NativeViewHostProvider)
	if provider == nil {
		return nil
	}
	return provider.NativeViewHost()
}

func (n *NativeViewBase) update(props NativeViewProps) {
	if n == nil {
		return
	}
	n.revision++
	if props == nil {
		props = make(NativeViewProps)
	}
	props["_revision"] = n.revision
	n.props = props
	n.Invalidate()
}

// OnAttachedToWindow implements AttachHandler.
func (n *NativeViewBase) OnAttachedToWindow(v *View) {
	if n == nil || n.attached {
		return
	}
	n.windowVisible = true
	n.Invalidate()
}

// OnDetachedFromWindow implements DetachHandler.
func (n *NativeViewBase) OnDetachedFromWindow(*View) {
	if n == nil || !n.attached {
		return
	}
	if host := n.nativeHost(); host != nil {
		host.DetachNativeView(n.nativeID)
	}
	n.attached = false
}

// OnVisibilityChanged implements VisibilityHandler.
func (n *NativeViewBase) OnVisibilityChanged(*View) {
	n.sync()
}

// OnWindowVisibilityChanged implements WindowVisibilityHandler.
func (n *NativeViewBase) OnWindowVisibilityChanged(_ *View, visible bool) {
	n.windowVisible = visible
	n.Invalidate()
}

// DrawContent keeps the native frame and visibility synchronized. It also
// draws a background while the native backend is unavailable.
func (n *NativeViewBase) DrawContent(v *View, c Canvas, bounds Rect) {
	if n == nil || v == nil {
		return
	}
	if !n.attached {
		if host := n.nativeHost(); host != nil {
			n.attached = host.AttachNativeView(n.nativeID, n.kind, n.props)
		}
	}
	if n.attached {
		n.sync()
		return
	}
	c.DrawRect(bounds, Paint{Color: v.Theme().Surface})
}

func (n *NativeViewBase) sync() {
	if n == nil || !n.attached {
		return
	}
	host := n.nativeHost()
	if host == nil {
		n.attached = false
		return
	}
	rect, visible := n.nativeRect()
	n.attached = host.UpdateNativeView(n.nativeID, n.kind, n.props, rect, visible)
}

func (n *NativeViewBase) syncFrame() {
	if n != nil {
		n.sync()
	}
}

func (n *NativeViewBase) nativeRect() (Rect, bool) {
	v := n.View
	if v == nil || v.root == nil || !n.windowVisible || !v.IsShown() || v.root.HasOverlay() {
		return Rect{}, false
	}
	rect := v.absoluteBounds()
	rootBounds := Rect{Right: v.root.width, Bottom: v.root.height}
	if intersect := intersectRect(rect, rootBounds); intersect != rect {
		rect = intersect
	}
	for ancestor := v.parentView(); ancestor != nil; ancestor = ancestor.parentView() {
		clip := ancestor.absoluteBounds().Inset(ancestor.padding)
		rect = intersectRect(rect, clip)
	}
	return rect, rect.Width() > 0 && rect.Height() > 0
}

func intersectRect(a, b Rect) Rect {
	rect := Rect{
		Left:   max(a.Left, b.Left),
		Top:    max(a.Top, b.Top),
		Right:  min(a.Right, b.Right),
		Bottom: min(a.Bottom, b.Bottom),
	}
	if rect.Right < rect.Left {
		rect.Right = rect.Left
	}
	if rect.Bottom < rect.Top {
		rect.Bottom = rect.Top
	}
	return rect
}
