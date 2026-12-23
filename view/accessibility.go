package view

// AccessibilityRole describes the semantic kind of a view.
type AccessibilityRole string

const (
	AccessibilityGroup       AccessibilityRole = "group"
	AccessibilityButton      AccessibilityRole = "button"
	AccessibilityStaticText  AccessibilityRole = "static_text"
	AccessibilityTextField   AccessibilityRole = "text_field"
	AccessibilityCheckBox    AccessibilityRole = "checkbox"
	AccessibilityRadioButton AccessibilityRole = "radio_button"
	AccessibilityImage       AccessibilityRole = "image"
	AccessibilityPopupButton AccessibilityRole = "popup_button"
)

// AccessibilityAnnouncementPriority controls urgency for live updates.
type AccessibilityAnnouncementPriority uint8

const (
	AccessibilityAnnouncementPolite AccessibilityAnnouncementPriority = iota
	AccessibilityAnnouncementAssertive
)

// AccessibilityAnnouncer is optionally implemented by Context.
type AccessibilityAnnouncer interface {
	Announce(text string, priority AccessibilityAnnouncementPriority) bool
}

// AccessibilityLiveRegion makes text changes on this View or descendants
// announce themselves.
type AccessibilityLiveRegion uint8

const (
	AccessibilityLiveOff AccessibilityLiveRegion = iota
	AccessibilityLivePolite
	AccessibilityLiveAssertive
)

// AccessibilityNode is a platform-neutral snapshot of one accessible View.
type AccessibilityNode struct {
	ID            uint64
	Role          AccessibilityRole
	Label         string
	Value         string
	Help          string
	Frame         Rect
	Focused       bool
	Disabled      bool
	Checked       bool
	Checkable     bool
	PressAction   bool
	DefaultAction string
}

// AccessibilityInfo lets custom widgets contribute semantics.
type AccessibilityInfo struct {
	Role        AccessibilityRole
	Label       string
	Value       string
	Help        string
	Checkable   bool
	Checked     bool
	PressAction bool
}

// AccessibilityProvider is implemented by custom widget content.
type AccessibilityProvider interface {
	AccessibilityInfo(*View) AccessibilityInfo
}

// AccessibilityTree returns accessible nodes in paint order.
func (h *ViewHost) AccessibilityTree() []AccessibilityNode {
	if h == nil || h.root == nil {
		return nil
	}
	return h.root.accessibilityNodes()
}

// PerformAccessibilityAction invokes a supported action on an accessible node.
func (h *ViewHost) PerformAccessibilityAction(id uint64, action string) bool {
	if h == nil || h.root == nil {
		return false
	}
	view := h.root.findAccessibilityView(id)
	if view == nil || view.isDisabled() || !view.IsShown() {
		return false
	}
	switch action {
	case "press", "default":
		return view.PerformClick()
	case "focus":
		if !view.focusable {
			return false
		}
		h.root.setFocus(view, true)
		return true
	default:
		return false
	}
}

func (r *viewRoot) accessibilityNodes() []AccessibilityNode {
	var nodes []AccessibilityNode
	var walk func(*View)
	walk = func(v *View) {
		if v == nil || v.visibility != Visible {
			return
		}
		if info, ok := v.accessibilityInfo(); ok && v.accessible {
			defaultAction := "focus"
			if info.PressAction {
				defaultAction = "press"
			}
			nodes = append(nodes, AccessibilityNode{
				ID:            v.accessibilityID,
				Role:          info.Role,
				Label:         info.Label,
				Value:         info.Value,
				Help:          info.Help,
				Frame:         v.absoluteBounds(),
				Focused:       r.focus == v,
				Disabled:      v.isDisabled(),
				Checked:       info.Checked,
				Checkable:     info.Checkable,
				PressAction:   info.PressAction,
				DefaultAction: defaultAction,
			})
		}
		for _, child := range v.orderedLayerChildren() {
			walk(child)
		}
	}
	walk(r.content)
	for _, entry := range r.overlays {
		walk(entry.view)
	}
	return nodes
}

func (r *viewRoot) findAccessibilityView(id uint64) *View {
	if r == nil || id == 0 {
		return nil
	}
	var found *View
	var walk func(*View)
	walk = func(v *View) {
		if v == nil || found != nil {
			return
		}
		if v.accessibilityID == id {
			found = v
			return
		}
		for _, child := range v.orderedLayerChildren() {
			walk(child)
		}
	}
	walk(r.content)
	for _, entry := range r.overlays {
		walk(entry.view)
	}
	return found
}

func (v *View) accessibilityInfo() (AccessibilityInfo, bool) {
	if v == nil {
		return AccessibilityInfo{}, false
	}
	if provider, ok := v.content.(AccessibilityProvider); ok {
		info := provider.AccessibilityInfo(v)
		if info.Label == "" {
			info.Label = v.contentDescription
		}
		if info.Help == "" {
			info.Help = v.tooltip
		}
		return info, info.Role != ""
	}
	info := AccessibilityInfo{
		Role:  v.accessibilityRole,
		Label: v.contentDescription,
		Value: v.accessibilityValue,
		Help:  v.tooltip,
	}
	switch widget := v.content.(type) {
	case *Button:
		if info.Role == "" {
			info.Role = AccessibilityButton
		}
		if info.Label == "" {
			info.Label = widget.GetText()
		}
		info.PressAction = true
	case *EditText:
		if info.Role == "" {
			info.Role = AccessibilityTextField
		}
		if info.Label == "" {
			info.Label = widget.hint
		}
		if info.Value == "" {
			info.Value = string(widget.text)
		}
	case *CheckBox:
		if info.Role == "" {
			info.Role = AccessibilityCheckBox
		}
		if info.Label == "" {
			info.Label = widget.GetText()
		}
		info.Checkable = true
		info.Checked = widget.IsChecked()
		info.PressAction = true
	case *RadioButton:
		if info.Role == "" {
			info.Role = AccessibilityRadioButton
		}
		if info.Label == "" {
			info.Label = widget.GetText()
		}
		info.Checkable = true
		info.Checked = widget.IsChecked()
		info.PressAction = true
	case *Spinner:
		if info.Role == "" {
			info.Role = AccessibilityPopupButton
		}
		if info.Value == "" {
			info.Value = widget.SelectedText()
		}
		info.PressAction = true
	case *ImageView:
		if info.Role == "" {
			info.Role = AccessibilityImage
		}
	case *TextView:
		if info.Role == "" {
			info.Role = AccessibilityStaticText
		}
		if info.Label == "" {
			info.Label = widget.GetText()
		}
	}
	return info, info.Role != ""
}

// SetAccessibilityLiveRegion controls automatic announcements for changes in
// this subtree. The default is off.
func (v *View) SetAccessibilityLiveRegion(region AccessibilityLiveRegion) *View {
	if v != nil {
		v.liveRegion = region
	}
	return v
}

func (v *View) announceLive(text string) {
	if v == nil || text == "" {
		return
	}
	root := v.uiRoot.Load()
	if root != nil {
		root.enqueueAnnouncement(v, text)
	}
}

func (v *View) announceLiveNow(text string) {
	if v == nil || text == "" {
		return
	}
	for node := v; node != nil; node = node.parentView() {
		if node.liveRegion == AccessibilityLiveOff {
			continue
		}
		priority := AccessibilityAnnouncementPolite
		if node.liveRegion == AccessibilityLiveAssertive {
			priority = AccessibilityAnnouncementAssertive
		}
		if announcer, ok := node.ctx.(AccessibilityAnnouncer); ok {
			announcer.Announce(text, priority)
		}
		return
	}
}
