package view

// ReorderController tracks one drag-to-reorder transaction. The data source
// remains owned by the caller through OnMove.
type ReorderController struct {
	list    *VirtualListView
	from    int
	target  int
	active  bool
	onMove  func(from, to int) bool
	onState func(active bool, from, target int)
}

// NewReorderController creates a reorder transaction model.
func NewReorderController(list *VirtualListView) *ReorderController {
	return &ReorderController{list: list, from: -1, target: -1}
}

func (r *ReorderController) OnMove(fn func(from, to int) bool) *ReorderController {
	if r != nil {
		r.onMove = fn
	}
	return r
}

func (r *ReorderController) OnStateChanged(fn func(active bool, from, target int)) *ReorderController {
	if r != nil {
		r.onState = fn
	}
	return r
}

func (r *ReorderController) Begin(position int) bool {
	if r == nil || position < 0 || r.list == nil || r.list.adapter == nil || position >= r.list.adapter.Count() {
		return false
	}
	r.active = true
	r.from = position
	r.target = position
	r.notifyState()
	return true
}

func (r *ReorderController) UpdateTarget(position int) {
	if r == nil || !r.active || r.list == nil || r.list.adapter == nil {
		return
	}
	r.target = min(max(position, 0), max(r.list.adapter.Count()-1, 0))
	r.notifyState()
}

func (r *ReorderController) Commit() bool {
	if r == nil || !r.active {
		return false
	}
	from, to := r.from, r.target
	r.Cancel()
	if from == to || r.onMove == nil {
		return from == to
	}
	return r.onMove(from, to)
}

func (r *ReorderController) Cancel() {
	if r == nil {
		return
	}
	r.active = false
	r.from = -1
	r.target = -1
	r.notifyState()
}

func (r *ReorderController) Active() bool {
	return r != nil && r.active
}

func (r *ReorderController) State() (from, target int) {
	if r == nil {
		return -1, -1
	}
	return r.from, r.target
}

func (r *ReorderController) notifyState() {
	if r.onState != nil {
		r.onState(r.active, r.from, r.target)
	}
}
