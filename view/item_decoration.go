package view

// ItemInfo identifies an item before it is measured.
type ItemInfo struct {
	Position int
	ViewType ItemViewType
	StableID int64
}

// DecorationState describes the current virtual-list viewport.
type DecorationState struct {
	ScrollOffset  float32
	Viewport      Size
	ContentExtent Size
}

// ItemDecoration adds item offsets and shared drawing.
type ItemDecoration interface {
	ItemOffsets(info ItemInfo, viewport Size) Insets
	DrawBehindItems(canvas Canvas, parent ViewRef, state DecorationState, visible []ItemLayout)
	DrawOverItems(canvas Canvas, parent ViewRef, state DecorationState, visible []ItemLayout)
}

// ItemAnimator defines optional item transition hooks.
type ItemAnimator interface {
	AnimateAdd(holder *ViewHolder)
	AnimateRemove(holder *ViewHolder, done func())
	AnimateMove(holder *ViewHolder, from, to Rect)
	AnimateChange(holder *ViewHolder, old, new Rect)
	Advance(frame FrameTime) bool
	CancelAll()
}
