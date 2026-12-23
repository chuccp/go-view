package view

import "sort"

// SelectionMode controls how many items a SelectionController may select.
type SelectionMode uint8

const (
	SelectionMultiple SelectionMode = iota
	SelectionSingle
)

// SelectionChange describes one selection mutation.
type SelectionChange struct {
	StableID int64
	Selected bool
}

// SelectionController stores selected stable IDs for a VirtualListView.
type SelectionController struct {
	list     *VirtualListView
	mode     SelectionMode
	selected map[int64]struct{}
	onChange func(SelectionChange)
}

// NewSelectionController creates an empty selection model.
func NewSelectionController(list *VirtualListView) *SelectionController {
	return &SelectionController{list: list, selected: make(map[int64]struct{})}
}

func (s *SelectionController) SetMode(mode SelectionMode) *SelectionController {
	if s == nil {
		return s
	}
	s.mode = mode
	if mode == SelectionSingle && len(s.selected) > 1 {
		for id := range s.selected {
			delete(s.selected, id)
			if s.onChange != nil {
				s.onChange(SelectionChange{StableID: id})
			}
		}
	}
	return s
}

func (s *SelectionController) OnChanged(fn func(SelectionChange)) *SelectionController {
	if s != nil {
		s.onChange = fn
	}
	return s
}

func (s *SelectionController) IsSelected(position int) bool {
	_, ok := s.selected[s.stableID(position)]
	return ok && s.stableID(position) != NoStableID
}

func (s *SelectionController) Toggle(position int) bool {
	if s == nil {
		return false
	}
	id := s.stableID(position)
	if id == NoStableID {
		return false
	}
	if _, ok := s.selected[id]; ok {
		delete(s.selected, id)
		if s.onChange != nil {
			s.onChange(SelectionChange{StableID: id})
		}
		return true
	}
	if s.mode == SelectionSingle {
		s.Clear()
	}
	s.selected[id] = struct{}{}
	if s.onChange != nil {
		s.onChange(SelectionChange{StableID: id, Selected: true})
	}
	return true
}

func (s *SelectionController) Select(position int) bool {
	if s == nil || s.IsSelected(position) {
		return s != nil && s.IsSelected(position)
	}
	return s.Toggle(position)
}

func (s *SelectionController) Clear() {
	if s == nil || len(s.selected) == 0 {
		return
	}
	for id := range s.selected {
		delete(s.selected, id)
		if s.onChange != nil {
			s.onChange(SelectionChange{StableID: id})
		}
	}
}

func (s *SelectionController) Count() int {
	if s == nil {
		return 0
	}
	return len(s.selected)
}

func (s *SelectionController) SelectedIDs() []int64 {
	if s == nil || len(s.selected) == 0 {
		return nil
	}
	result := make([]int64, 0, len(s.selected))
	for id := range s.selected {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func (s *SelectionController) stableID(position int) int64 {
	if s == nil || s.list == nil || s.list.adapter == nil ||
		position < 0 || position >= s.list.adapter.Count() {
		return NoStableID
	}
	stable, ok := s.list.adapter.(StableIDAdapter)
	if !ok {
		return NoStableID
	}
	return stable.StableID(position)
}
