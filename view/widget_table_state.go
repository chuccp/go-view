package view

func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// SaveViewState stores selection and scroll.
func (t *TableView) SaveViewState(_ *View, state StateWriter) {
	if t == nil || state == nil {
		return
	}
	state.PutFloat("scrollX", t.scrollX)
	state.PutFloat("scrollY", t.scrollY)
	rows := t.SelectedRows()
	bytes := make([]byte, len(rows)*4)
	for i, row := range rows {
		bytes[i*4] = byte(row)
		bytes[i*4+1] = byte(row >> 8)
		bytes[i*4+2] = byte(row >> 16)
		bytes[i*4+3] = byte(row >> 24)
	}
	state.PutBytes("selection", bytes)
}

// RestoreViewState restores selection and scroll.
func (t *TableView) RestoreViewState(v *View, state StateReader) {
	if t == nil || state == nil {
		return
	}
	if scroll, ok := state.GetFloat("scrollX"); ok {
		t.scrollX = max(scroll, 0)
	}
	if scroll, ok := state.GetFloat("scrollY"); ok {
		t.scrollY = max(scroll, 0)
	}
	if data, ok := state.GetBytes("selection"); ok {
		t.selected = make(map[int]bool, len(data)/4)
		for i := 0; i+3 < len(data); i += 4 {
			row := int(data[i]) | int(data[i+1])<<8 | int(data[i+2])<<16 | int(data[i+3])<<24
			t.selected[row] = true
			t.lastSelected = max(t.lastSelected, row)
		}
	}
	if v != nil {
		v.Invalidate()
	}
}
