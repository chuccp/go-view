package view

import (
	"errors"
	"sync"
)

var (
	// ErrFileDropClosed reports use of a closed FileDrop binding.
	ErrFileDropClosed = errors.New("goview: file drop binding is closed")
	// ErrFileDropWindow reports a target View from another Window context.
	ErrFileDropWindow = errors.New("goview: file drop target belongs to another Window")
	// ErrFileDropView reports a missing or unusable target View.
	ErrFileDropView = errors.New("goview: file drop target is required")
)

// FileDrop binds file drag-drop behavior to one or more Views owned by the
// same Window context. It mirrors media.VideoPlayer's context-scoped binding
// model: the binding is not a View and can move between existing Views.
type FileDrop struct {
	mu sync.RWMutex

	ctx     Context
	views   map[*View]struct{}
	binding *fileDropBinding

	filter func(string) bool
	enter  func(*View, *DragEvent)
	over   func(*View, *DragEvent)
	leave  func(*View, *DragEvent)
	drop   func(*View, *DragEvent)
	closed bool
}

type fileDropBinding struct {
	drop *FileDrop
}

// NewFileDrop creates a Window-scoped file drop binding. It does not create or
// own a View; call BindView or BindViews to attach it.
func NewFileDrop(ctx Context) *FileDrop {
	return &FileDrop{
		ctx:     ctx,
		views:   make(map[*View]struct{}),
		binding: &fileDropBinding{},
	}
}

// SetFileFilter limits accepted and delivered files to paths where keep
// returns true. A nil filter accepts every dragged file.
func (d *FileDrop) SetFileFilter(keep func(string) bool) *FileDrop {
	if d == nil {
		return d
	}
	d.mu.Lock()
	d.filter = keep
	d.mu.Unlock()
	return d
}

// OnDragEnter registers a callback for a compatible file drag entering a
// bound View. Set event.Accepted to false to reject the drag.
func (d *FileDrop) OnDragEnter(fn func(*View, *DragEvent)) *FileDrop {
	if d != nil {
		d.mu.Lock()
		d.enter = fn
		d.mu.Unlock()
	}
	return d
}

// OnDragOver registers a callback for file drag movement over a bound View.
// Set event.Accepted to false when the current drag should not be accepted.
func (d *FileDrop) OnDragOver(fn func(*View, *DragEvent)) *FileDrop {
	if d != nil {
		d.mu.Lock()
		d.over = fn
		d.mu.Unlock()
	}
	return d
}

// OnDragLeave registers a callback when a file drag leaves a bound View.
func (d *FileDrop) OnDragLeave(fn func(*View, *DragEvent)) *FileDrop {
	if d != nil {
		d.mu.Lock()
		d.leave = fn
		d.mu.Unlock()
	}
	return d
}

// OnDrop registers a callback after compatible files are dropped on a bound
// View. event.Data.Files contains only paths accepted by the file filter.
func (d *FileDrop) OnDrop(fn func(*View, *DragEvent)) *FileDrop {
	if d != nil {
		d.mu.Lock()
		d.drop = fn
		d.mu.Unlock()
	}
	return d
}

// BindView attaches this binding to a View. Binding the same View again is a
// no-op. A View may be rebound from another FileDrop at any time.
func (d *FileDrop) BindView(target ViewRef) error {
	return d.BindViews(target)
}

// BindViews attaches this binding to every target in one transaction. All
// Views must belong to the context passed to NewFileDrop.
func (d *FileDrop) BindViews(targets ...ViewRef) error {
	if d == nil {
		return ErrFileDropClosed
	}
	bases, err := d.bindableViews(targets)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrFileDropClosed
	}
	d.binding.drop = d
	for _, target := range bases {
		target.dragDrop = d.binding
		d.views[target] = struct{}{}
	}
	return nil
}

// RebindView atomically moves one binding from oldTarget to newTarget. The
// new target is validated before the old target is detached.
func (d *FileDrop) RebindView(oldTarget, newTarget ViewRef) error {
	if baseViewOf(oldTarget) == baseViewOf(newTarget) {
		return d.BindView(newTarget)
	}
	if err := d.BindView(newTarget); err != nil {
		return err
	}
	d.UnbindView(oldTarget)
	return nil
}

// UnbindView detaches this binding from target. A different binding already
// installed on target is preserved.
func (d *FileDrop) UnbindView(target ViewRef) bool {
	if d == nil {
		return false
	}
	base := baseViewOf(target)
	if base == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, bound := d.views[base]
	delete(d.views, base)
	if base.dragDrop == d.binding {
		base.dragDrop = nil
	}
	return bound
}

// Close detaches every View still owned by this binding. It is safe to call
// more than once.
func (d *FileDrop) Close() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.closed = true
	for target := range d.views {
		if target.dragDrop == d.binding {
			target.dragDrop = nil
		}
	}
	clear(d.views)
	d.enter = nil
	d.over = nil
	d.leave = nil
	d.drop = nil
}

func (d *FileDrop) bindableViews(targets []ViewRef) ([]*View, error) {
	if d == nil {
		return nil, ErrFileDropClosed
	}
	d.mu.RLock()
	closed := d.closed
	d.mu.RUnlock()
	if closed {
		return nil, ErrFileDropClosed
	}
	seen := make(map[*View]struct{}, len(targets))
	bases := make([]*View, 0, len(targets))
	for _, target := range targets {
		base := baseViewOf(target)
		if base == nil {
			return nil, ErrFileDropView
		}
		if base.ctx != d.ctx {
			return nil, ErrFileDropWindow
		}
		if _, exists := seen[base]; exists {
			continue
		}
		seen[base] = struct{}{}
		bases = append(bases, base)
	}
	return bases, nil
}

func baseViewOf(target ViewRef) *View {
	if target == nil {
		return nil
	}
	return target.BaseView()
}

func (b *fileDropBinding) OnDragEnter(v *View, event *DragEvent) bool {
	if b == nil || b.drop == nil {
		return false
	}
	return b.drop.handleDragEnter(v, event)
}

func (b *fileDropBinding) OnDragOver(v *View, event *DragEvent) bool {
	if b == nil || b.drop == nil {
		return false
	}
	return b.drop.handleDragOver(v, event)
}

func (b *fileDropBinding) OnDragLeave(v *View, event *DragEvent) {
	if b != nil && b.drop != nil {
		b.drop.handleDragLeave(v, event)
	}
}

func (b *fileDropBinding) OnDrop(v *View, event *DragEvent) {
	if b != nil && b.drop != nil {
		b.drop.handleDrop(v, event)
	}
}

func (d *FileDrop) handleDragEnter(v *View, event *DragEvent) bool {
	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		return false
	}
	filter, fn := d.filter, d.enter
	d.mu.RUnlock()
	if !prepareDropEvent(event, filter) {
		return false
	}
	event.Accepted = true
	if fn != nil {
		fn(v, event)
	}
	return event.Accepted
}

func (d *FileDrop) handleDragOver(v *View, event *DragEvent) bool {
	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		return false
	}
	filter, fn := d.filter, d.over
	d.mu.RUnlock()
	if !prepareDropEvent(event, filter) {
		return false
	}
	event.Accepted = true
	if fn != nil {
		fn(v, event)
	}
	return event.Accepted
}

func (d *FileDrop) handleDragLeave(v *View, event *DragEvent) {
	d.mu.RLock()
	fn := d.leave
	d.mu.RUnlock()
	if fn != nil {
		fn(v, event)
	}
}

func (d *FileDrop) handleDrop(v *View, event *DragEvent) {
	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		event.Accepted = false
		return
	}
	filter, fn := d.filter, d.drop
	d.mu.RUnlock()
	if !prepareDropEvent(event, filter) {
		event.Accepted = false
		return
	}
	event.Accepted = true
	if fn != nil {
		fn(v, event)
	}
}

func prepareDropEvent(event *DragEvent, filter func(string) bool) bool {
	if event == nil || len(event.Data.Files) == 0 {
		return false
	}
	if filter == nil {
		return true
	}
	files := make([]string, 0, len(event.Data.Files))
	for _, path := range event.Data.Files {
		if filter(path) {
			files = append(files, path)
		}
	}
	event.Data.Files = files
	return len(files) > 0
}
