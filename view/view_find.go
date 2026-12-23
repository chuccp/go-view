package view

// Widget returns the concrete widget bound to the view, for example *TextView
// or *Button. It returns nil for a plain View or a custom view without a
// widget object.
func (v *View) Widget() any {
	if v == nil {
		return nil
	}
	return v.content
}

// FindWidget finds a view by numeric id and returns its concrete widget as *T.
func FindWidget[T any](root ViewRef, id int) (*T, bool) {
	if root == nil {
		return nil, false
	}
	base := root.BaseView()
	if base == nil {
		return nil, false
	}
	return viewWidget[T](base.findViewById(id))
}

// viewWidget returns view as *T, either through the widget bound to it or, for
// T = View, as the view node itself.
func viewWidget[T any](view *View) (*T, bool) {
	if view == nil {
		return nil, false
	}
	if w, ok := any(view).(*T); ok {
		return w, true
	}
	w, ok := view.content.(*T)
	return w, ok
}

// FindViewById finds the view whose name/id is id and returns its concrete
// widget as *T. An empty id matches nothing.
func (v *View) FindViewById[T any](id string) (*T, bool) {
	if v == nil || id == "" {
		return nil, false
	}
	return viewWidget[T](v.findViewById(ID(id)))
}

// FindViewByName finds the first view matching any of names below v and
// returns its concrete widget as *T. Names are matched in order.
func (v *View) FindViewByName[T any](names ...string) (*T, bool) {
	if v == nil {
		return nil, false
	}
	for _, name := range names {
		if w, ok := v.FindViewById[T](name); ok {
			return w, true
		}
	}
	return nil, false
}

// FindViewsByName returns every view below v matching any of names as its
// widget *T, in depth-first tree order. A view may carry several names only
// through duplicate ids; duplicates are returned once.
func (v *View) FindViewsByName[T any](names ...string) []*T {
	if v == nil || len(names) == 0 {
		return nil
	}
	ids := make(map[int]struct{}, len(names))
	for _, name := range names {
		if name != "" {
			ids[ID(name)] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var views []*T
	walkTreeUntil(v, func(node *View) bool {
		if _, ok := ids[node.id]; !ok {
			return false
		}
		if w, ok := viewWidget[T](node); ok {
			views = append(views, w)
		}
		return false
	})
	return views
}

// FindViewByTag finds the first view below v whose element tag matches tag and
// returns its concrete widget as *T, in depth-first tree order. Tags identify
// widget kinds ("TextView", "Button") or custom XML element names ("div"); an
// empty tag matches nothing.
func (v *View) FindViewByTag[T any](tag string) (*T, bool) {
	if v == nil || tag == "" {
		return nil, false
	}
	var found *T
	var ok bool
	walkTreeUntil(v, func(node *View) bool {
		if node.GetTag() != tag {
			return false
		}
		found, ok = viewWidget[T](node)
		return ok
	})
	return found, ok
}

// FindViewsByTag returns every view below v whose element tag matches tag as
// its widget *T, in depth-first tree order. An empty tag matches nothing.
func (v *View) FindViewsByTag[T any](tag string) []*T {
	if v == nil || tag == "" {
		return nil
	}
	var views []*T
	walkTreeUntil(v, func(node *View) bool {
		if node.GetTag() == tag {
			if w, ok := viewWidget[T](node); ok {
				views = append(views, w)
			}
		}
		return false
	})
	return views
}

// GetWidth returns the measured width in DIPs.
