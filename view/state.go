package view

import "strconv"

// StateWriter is the write side of a view-state bundle. *goview.Bundle
// implements it, so Window state and view state can share one snapshot.
type StateWriter interface {
	PutString(key, value string)
	PutInt(key string, value int)
	PutBool(key string, value bool)
	PutFloat(key string, value float32)
	PutBytes(key string, value []byte)
}

// StateReader is the read side of a view-state bundle.
type StateReader interface {
	GetString(key string) (string, bool)
	GetInt(key string) (int, bool)
	GetBool(key string) (bool, bool)
	GetFloat(key string) (float32, bool)
	GetBytes(key string) ([]byte, bool)
}

// StateSaver is implemented by a custom widget that wants automatic state
// saving. It is called only for views with a non-zero ID. Keys written to
// state are namespaced by the framework for this view.
type StateSaver interface {
	SaveViewState(v *View, state StateWriter)
}

// StateRestorer restores state previously written by StateSaver.
type StateRestorer interface {
	RestoreViewState(v *View, state StateReader)
}

const (
	stateViewPrefix       = "go-view.view."
	stateFocusKey         = "go-view.focus"
	stateFocusKeyboardKey = "go-view.focus.keyboard"
)

// SaveViewState writes the state of all identified views and the focused view
// ID into state. It is called by the Window layer before OnHide.
func (h *ViewHost) SaveViewState(state StateWriter) {
	if h == nil || h.root == nil || state == nil {
		return
	}
	walkTree(h.root.content, func(v *View) {
		if v.id == NoID {
			return
		}
		saver, ok := v.content.(StateSaver)
		if !ok {
			return
		}
		saver.SaveViewState(v, prefixedStateWriter{
			prefix: stateViewPrefix + strconv.Itoa(v.id) + ".",
			state:  state,
		})
	})
	if h.root.focus != nil && h.root.focus.id != NoID {
		state.PutInt(stateFocusKey, h.root.focus.id)
		state.PutBool(stateFocusKeyboardKey, h.root.keyboardMode)
	}
}

// RestoreViewState restores identified views and focus by ID. It is called by
// the Window layer after the replacement view tree has been attached.
func (h *ViewHost) RestoreViewState(state StateReader) {
	if h == nil || h.root == nil || state == nil {
		return
	}
	walkTree(h.root.content, func(v *View) {
		if v.id == NoID {
			return
		}
		restorer, ok := v.content.(StateRestorer)
		if !ok {
			return
		}
		restorer.RestoreViewState(v, prefixedStateReader{
			prefix: stateViewPrefix + strconv.Itoa(v.id) + ".",
			state:  state,
		})
	})
	id, ok := state.GetInt(stateFocusKey)
	if !ok || id == NoID || h.root.content == nil {
		return
	}
	if v := h.root.content.findViewById(id); v != nil {
		keyboard, _ := state.GetBool(stateFocusKeyboardKey)
		h.root.setFocus(v, keyboard)
	}
}

type prefixedStateWriter struct {
	prefix string
	state  StateWriter
}

func (w prefixedStateWriter) PutString(key, value string) {
	w.state.PutString(w.prefix+key, value)
}

func (w prefixedStateWriter) PutInt(key string, value int) {
	w.state.PutInt(w.prefix+key, value)
}

func (w prefixedStateWriter) PutBool(key string, value bool) {
	w.state.PutBool(w.prefix+key, value)
}

func (w prefixedStateWriter) PutFloat(key string, value float32) {
	w.state.PutFloat(w.prefix+key, value)
}

func (w prefixedStateWriter) PutBytes(key string, value []byte) {
	w.state.PutBytes(w.prefix+key, value)
}

type prefixedStateReader struct {
	prefix string
	state  StateReader
}

func (r prefixedStateReader) GetString(key string) (string, bool) {
	return r.state.GetString(r.prefix + key)
}

func (r prefixedStateReader) GetInt(key string) (int, bool) {
	return r.state.GetInt(r.prefix + key)
}

func (r prefixedStateReader) GetBool(key string) (bool, bool) {
	return r.state.GetBool(r.prefix + key)
}

func (r prefixedStateReader) GetFloat(key string) (float32, bool) {
	return r.state.GetFloat(r.prefix + key)
}

func (r prefixedStateReader) GetBytes(key string) ([]byte, bool) {
	return r.state.GetBytes(r.prefix + key)
}
