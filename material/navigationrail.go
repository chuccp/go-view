package material

import "github.com/chuccp/go-view/view"

// NavigationDestination describes one navigation rail item.
type NavigationDestination struct {
	ID       string
	Label    string
	Icon     *view.SVG
	Disabled bool
}

// NavigationRail is a vertical set of primary destinations.
type NavigationRail struct {
	*view.ViewGroup
	layout *view.LinearLayout

	destinations []NavigationDestination
	buttons      map[string]*view.Button
	selected     string
	onSelected   func(NavigationDestination)
}

// NewNavigationRail creates an empty navigation rail.
func NewNavigationRail(ctx view.Context) *NavigationRail {
	rail := &NavigationRail{buttons: make(map[string]*view.Button)}
	rail.ViewGroup = view.NewCustomViewGroup(ctx, rail)
	rail.layout = view.NewLinearLayout(ctx, view.Vertical)
	rail.layout.SetGap(8)
	rail.layout.Padding(8)
	return rail
}

// SetDestinations replaces rail items.
func (r *NavigationRail) SetDestinations(destinations []NavigationDestination) *NavigationRail {
	if r == nil {
		return nil
	}
	r.destinations = append([]NavigationDestination(nil), destinations...)
	r.buttons = make(map[string]*view.Button, len(destinations))
	r.ViewGroup.RemoveAllViews()
	for _, destination := range destinations {
		item := NewButton(r.Context(), destination.Label, Text)
		item.SetMinimumHeight(48)
		item.SetGravity(view.GravityLeft)
		if destination.Icon != nil {
			item.SetIcon(destination.Icon, 20)
		}
		item.SetEnabled(!destination.Disabled)
		item.SetContentDescription(destination.Label)
		id := destination.ID
		item.OnClick(func(*view.Event) { r.selectID(id, true) })
		r.buttons[id] = item
		r.ViewGroup.AddView(item, view.LayoutParams{Width: view.MatchParent})
	}
	r.selectID(r.selected, false)
	r.RequestLayout()
	return r
}

// SetSelected selects a destination without firing callbacks.
func (r *NavigationRail) SetSelected(id string) *NavigationRail {
	if r != nil {
		r.selectID(id, false)
	}
	return r
}

// SelectedID returns the selected destination ID.
func (r *NavigationRail) SelectedID() string {
	if r == nil {
		return ""
	}
	return r.selected
}

// OnSelected installs a selection callback.
func (r *NavigationRail) OnSelected(fn func(NavigationDestination)) *NavigationRail {
	if r != nil {
		r.onSelected = fn
	}
	return r
}

func (r *NavigationRail) selectID(id string, notify bool) {
	if r == nil {
		return
	}
	var chosen *NavigationDestination
	for i := range r.destinations {
		destination := &r.destinations[i]
		if destination.ID != id || destination.Disabled {
			continue
		}
		chosen = destination
		break
	}
	if chosen == nil {
		return
	}
	r.selected = id
	for itemID, button := range r.buttons {
		variant := Text
		if itemID == id {
			variant = Tonal
		}
		StyleButton(button, variant)
	}
	r.RequestLayout()
	r.Invalidate()
	if notify {
		r.EmitEvent(view.EventChange)
		if r.onSelected != nil {
			r.onSelected(*chosen)
		}
	}
}

// MeasureContent implements view.Measurer.
func (r *NavigationRail) MeasureContent(v *view.View, c view.Canvas, width, height view.MeasureSpec) view.Size {
	if r == nil || r.layout == nil {
		return view.Size{}
	}
	return r.layout.MeasureContent(v, c, width, height)
}

// LayoutContent implements view.Layouter.
func (r *NavigationRail) LayoutContent(v *view.View, bounds view.Rect) {
	if r != nil && r.layout != nil {
		r.layout.LayoutContent(v, bounds)
	}
}

// SaveViewState saves the selected destination.
func (r *NavigationRail) SaveViewState(_ *view.View, state view.StateWriter) {
	if r != nil && state != nil {
		state.PutString("selected", r.selected)
	}
}

// RestoreViewState restores the selected destination.
func (r *NavigationRail) RestoreViewState(_ *view.View, state view.StateReader) {
	if r == nil || state == nil {
		return
	}
	if id, ok := state.GetString("selected"); ok {
		r.SetSelected(id)
	}
}
