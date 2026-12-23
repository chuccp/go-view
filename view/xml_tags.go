package view

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// XMLAttributeSetter receives non-universal attributes for a custom XML view.
// Resources is provided so callers can resolve @string, @color and @dimen
// values consistently with built-in controls.
type XMLAttributeSetter interface {
	SetXMLAttribute(name, value string, resources *Resources) error
}

// XMLViewContainer opts a custom XML view into child parsing.
type XMLViewContainer interface {
	XMLContainer() *ViewGroup
}

// SetXMLAttributeSetter installs a custom XML attribute handler without
// replacing the View's widget content. This keeps built-in widgets discoverable
// while allowing a design-system recipe to own tag-specific attributes.
func (v *View) SetXMLAttributeSetter(setter XMLAttributeSetter) *View {
	if v != nil {
		v.xmlSetter = setter
	}
	return v
}

type viewTagFactory func(Context) ViewRef

var (
	customViewTagsMu sync.RWMutex
	customViewTags   = make(map[string]viewTagFactory)
	xmlTagName       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
)

// RegisterViewTag adds an explicit custom XML tag factory. Built-in tags cannot
// be replaced. Registration is application-global; use UnregisterViewTag in
// tests or plugins that need isolated lifecycles.
func RegisterViewTag(name string, factory func(Context) ViewRef) error {
	name = strings.TrimSpace(name)
	if !xmlTagName.MatchString(name) {
		return fmt.Errorf("goview: invalid XML view tag %q", name)
	}
	if builtInViewTag(name) {
		return fmt.Errorf("goview: XML view tag %q is built in", name)
	}
	if factory == nil {
		return fmt.Errorf("goview: XML view tag %q factory is nil", name)
	}
	customViewTagsMu.Lock()
	defer customViewTagsMu.Unlock()
	if _, exists := customViewTags[name]; exists {
		return fmt.Errorf("goview: XML view tag %q is already registered", name)
	}
	customViewTags[name] = factory
	return nil
}

// UnregisterViewTag removes a custom tag. Built-in tags cannot be removed.
func UnregisterViewTag(name string) bool {
	customViewTagsMu.Lock()
	defer customViewTagsMu.Unlock()
	_, exists := customViewTags[name]
	delete(customViewTags, name)
	return exists
}

func lookupViewTag(name string) viewTagFactory {
	customViewTagsMu.RLock()
	defer customViewTagsMu.RUnlock()
	return customViewTags[name]
}

func builtInViewTag(name string) bool {
	switch name {
	case "LinearLayout", "FlexLayout", "GridLayout", "RadioGroup", "FrameLayout", "ScrollView",
		"TextView", "Button", "PrimaryButton", "EditText",
		"CheckBox", "RadioButton", "Spinner", "ImageView", "View",
		"ComboBox", "Autocomplete", "RichTextEditor", "Markdown", "SurfaceView",
		"CodeEditor", "DiffViewer":
		return true
	default:
		return false
	}
}

func isUniversalXMLAttribute(name string) bool {
	switch name {
	case "id", "layout_width", "layout_height", "minWidth", "minHeight",
		"layout_weight", "layout_gravity", "layout_flex", "layout_flexGrow",
		"layout_flexShrink", "layout_flexBasis", "layout_alignSelf",
		"layout_gridRow", "layout_gridColumn", "layout_gridRowSpan",
		"layout_gridColumnSpan", "layout_margin",
		"layout_marginLeft", "layout_marginTop", "layout_marginRight", "layout_marginBottom",
		"padding", "paddingLeft", "paddingTop", "paddingRight", "paddingBottom",
		"background", "visibility", "enabled", "clickable", "focusable",
		"contentDescription", "tooltip", "radius", "borderWidth", "borderColor",
		"textColor", "textSize", "bold", "onClick", "onLongClick", "onDoubleClick",
		"onContextMenu", "onValueChanged", "onSubmit", "onFocusChanged":
		return true
	default:
		return false
	}
}

func isEventXMLAttribute(name string) bool {
	switch name {
	case "onClick", "onLongClick", "onDoubleClick", "onContextMenu",
		"onValueChanged", "onSubmit", "onFocusChanged":
		return true
	default:
		return false
	}
}

func (inf *inflater) customView(n *xmlNode, factory viewTagFactory) (view *View, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = n.errorf("custom <%s> factory panic: %v", n.tag, recovered)
		}
	}()
	ref := factory(inf.ctx)
	if ref == nil || ref.BaseView() == nil {
		return nil, n.errorf("custom <%s> factory returned nil", n.tag)
	}
	view = ref.BaseView()
	view.content = ref
	return view, nil
}

func (inf *inflater) setCustomAttribute(view *View, n *xmlNode, attr xmlAttr) error {
	setter, ok := view.content.(XMLAttributeSetter)
	if !ok {
		setter, ok = view.xmlSetter, view.xmlSetter != nil
	}
	if !ok {
		return n.errorf("unknown attribute %q on <%s>", attr.name, n.tag)
	}
	if err := setter.SetXMLAttribute(attr.name, strings.TrimSpace(attr.value), inf.res); err != nil {
		return n.errorf("%s: %v", attr.name, err)
	}
	return nil
}
