package view

// SearchField is a single-line search input.
type SearchField struct {
	*EditText
	onSearch func(string)
}

// NewSearchField creates a search field.
func NewSearchField(ctx Context, text ...string) *SearchField {
	field := &SearchField{EditText: NewEditText(ctx, text...)}
	field.SetHint("Search")
	return field
}

// OnSearch installs a callback invoked on Enter or Escape.
func (s *SearchField) OnSearch(fn func(string)) *SearchField {
	if s != nil {
		s.onSearch = fn
	}
	return s
}

// Clear removes the query and emits a search callback.
func (s *SearchField) Clear() *SearchField {
	if s != nil {
		s.SetText("")
		if s.onSearch != nil {
			s.onSearch("")
		}
	}
	return s
}

// OnKeyDown handles search-specific keys before normal editing.
func (s *SearchField) HandleKeyDown(v *View, ev *Event) {
	if s == nil {
		return
	}
	if ev != nil && ev.Key == KeyEscape {
		s.Clear()
		ev.PreventDefault()
		return
	}
	s.EditText.HandleKeyDown(v, ev)
	if ev != nil && ev.Key == KeyEnter && s.onSearch != nil {
		s.onSearch(s.GetText())
	}
}
