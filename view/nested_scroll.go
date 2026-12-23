package view

// NestedScrollHost participates in nested scrolling.
type NestedScrollHost interface {
	DispatchNestedPreScroll(
		dx, dy float32,
	) (consumedX, consumedY float32, handled bool)
	DispatchNestedScroll(
		consumedX, consumedY,
		unconsumedX, unconsumedY float32,
	) (remainingX, remainingY float32)
	StopNestedScroll()
}

func nestedScrollHostOf(view *View) NestedScrollHost {
	for current := view; current != nil; current = current.parentView() {
		if host, ok := current.content.(NestedScrollHost); ok {
			return host
		}
	}
	return nil
}
