package view

// TransferItem is one MIME representation in a drag operation.
type TransferItem struct {
	MIME string
	Data []byte
}

// TransferData contains dragged MIME data and files.
type TransferData struct {
	Items []TransferItem
	Files []string
}

// DragEvent is delivered to a drop target.
type DragEvent struct {
	Target           *View
	Data             TransferData
	OffsetX, OffsetY float32
	Accepted         bool
}

// DragDropHandler receives drag lifecycle events.
type DragDropHandler interface {
	OnDragEnter(v *View, e *DragEvent) bool
	OnDragOver(v *View, e *DragEvent) bool
	OnDragLeave(v *View, e *DragEvent)
	OnDrop(v *View, e *DragEvent)
}

// SetDragDropHandler attaches a drag-drop handler directly to a View without
// replacing its content. The handler takes precedence over a DragDropHandler
// implemented by content.
func (v *View) SetDragDropHandler(handler DragDropHandler) *View {
	if v != nil {
		v.dragDrop = handler
	}
	return v
}

func (h *ViewHost) DragEnter(data TransferData, x, y float32) bool {
	return h != nil && h.root != nil && h.root.dragEnter(data, x, y)
}

func (h *ViewHost) DragOver(data TransferData, x, y float32) bool {
	return h != nil && h.root != nil && h.root.dragOver(data, x, y)
}

func (h *ViewHost) DragLeave() {
	if h != nil && h.root != nil {
		h.root.dragLeave()
	}
}

func (h *ViewHost) Drop(data TransferData, x, y float32) bool {
	return h != nil && h.root != nil && h.root.drop(data, x, y)
}

func (r *viewRoot) dragEnter(data TransferData, x, y float32) bool {
	target := r.dropTargetAt(x, y)
	if target == nil {
		r.dragLeave()
		return false
	}
	r.dragTarget = target
	ev := r.dragEvent(target, data, x, y)
	ev.Accepted = target.dragDropHandler().OnDragEnter(target, ev)
	r.dragAccepted = ev.Accepted
	target.Invalidate()
	return ev.Accepted
}

func (r *viewRoot) dragOver(data TransferData, x, y float32) bool {
	target := r.dropTargetAt(x, y)
	if target == nil {
		r.dragLeave()
		return false
	}
	if r.dragTarget != target {
		r.dragLeave()
		return r.dragEnter(data, x, y)
	}
	ev := r.dragEvent(target, data, x, y)
	ev.Accepted = target.dragDropHandler().OnDragOver(target, ev)
	r.dragAccepted = ev.Accepted
	target.Invalidate()
	return ev.Accepted
}

func (r *viewRoot) dragLeave() {
	if r == nil || r.dragTarget == nil {
		return
	}
	target := r.dragTarget
	ev := r.dragEvent(target, TransferData{}, r.mouseX, r.mouseY)
	target.dragDropHandler().OnDragLeave(target, ev)
	target.Invalidate()
	r.dragTarget = nil
	r.dragAccepted = false
}

func (r *viewRoot) drop(data TransferData, x, y float32) bool {
	target := r.dropTargetAt(x, y)
	if target == nil {
		target = r.dragTarget
	}
	if target == nil {
		return false
	}
	ev := r.dragEvent(target, data, x, y)
	ev.Accepted = r.dragAccepted
	target.dragDropHandler().OnDrop(target, ev)
	target.Invalidate()
	r.dragTarget = nil
	r.dragAccepted = false
	return ev.Accepted
}

func (r *viewRoot) dragEvent(target *View, data TransferData, x, y float32) *DragEvent {
	bounds := target.absoluteBounds()
	return &DragEvent{
		Target:  target,
		Data:    cloneTransferData(data),
		OffsetX: x - bounds.Left - target.padding.Left,
		OffsetY: y - bounds.Top - target.padding.Top,
	}
}

func (r *viewRoot) dropTargetAt(x, y float32) *View {
	target := r.hitTest(x, y)
	for target != nil {
		if target.dragDropHandler() != nil {
			return target
		}
		target = target.parentView()
	}
	return nil
}

func (v *View) dragDropHandler() DragDropHandler {
	if v == nil {
		return nil
	}
	if v.dragDrop != nil {
		return v.dragDrop
	}
	handler, _ := v.content.(DragDropHandler)
	return handler
}

func cloneTransferData(data TransferData) TransferData {
	out := TransferData{
		Items: make([]TransferItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, TransferItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	return out
}
