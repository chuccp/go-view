package view

// walkTree visits root and its descendants depth-first in tree order.
func walkTree(root *View, fn func(*View)) {
	walkTreeUntil(root, func(v *View) bool {
		fn(v)
		return false
	})
}

// walkTreeUntil visits root and its descendants depth-first. Returning true
// from fn stops the walk and makes walkTreeUntil return true.
func walkTreeUntil(root *View, fn func(*View) bool) bool {
	if root == nil {
		return false
	}
	if fn(root) {
		return true
	}
	for _, child := range root.children {
		if walkTreeUntil(child, fn) {
			return true
		}
	}
	return false
}

// walkAncestors visits v and its ancestors from the leaf upward. Returning
// true from fn stops the walk and makes walkAncestors return true.
func walkAncestors(v *View, fn func(*View) bool) bool {
	for n := v; n != nil; n = n.parentView() {
		if fn(n) {
			return true
		}
	}
	return false
}

// isWithinView reports whether v is ancestor or a descendant of it.
func isWithinView(v, ancestor *View) bool {
	return walkAncestors(v, func(n *View) bool { return n == ancestor })
}
