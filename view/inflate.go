package view

import (
	"strings"
)

type viewKind uint8

const (
	kindView viewKind = iota
	kindText
	kindEdit
	kindChoice
	kindLinear
	kindFlex
	kindGrid
	kindFrame
	kindScroll
	kindRadioGroup
	kindSpinner
	kindImage
	kindCustom
	kindTab
	kindCombo
	kindAutocomplete
	kindRichText
	kindMarkdown
	kindCode
	kindDiff
	kindSurface
)

type inflater struct {
	res         *Resources
	ctx         Context
	ids         map[int]string
	layoutStack []string
}

func (inf *inflater) buildLayout(name string, root *xmlNode) (*View, error) {
	for _, active := range inf.layoutStack {
		if active == name {
			return nil, root.errorf("include cycle: %s", strings.Join(append(inf.layoutStack, name), " -> "))
		}
	}
	inf.layoutStack = append(inf.layoutStack, name)
	defer func() { inf.layoutStack = inf.layoutStack[:len(inf.layoutStack)-1] }()

	v, err := inf.buildNode(root, nil)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, root.errorf("layout %q produced no view", name)
	}
	return v, nil
}

func (inf *inflater) buildNode(n *xmlNode, parent *ViewGroup) (*View, error) {
	if strings.TrimSpace(n.text) != "" {
		return nil, n.errorf("<%s> cannot contain text", n.tag)
	}
	if n.tag == "include" {
		return inf.buildInclude(n, parent)
	}

	view, kind, err := inf.newView(n)
	if err != nil {
		return nil, err
	}
	view.tag = n.tag // XML element name, including custom tags
	view.baseConfig = configFromXMLNode(n)
	configured, err := inf.nodeWithStyle(n)
	if err != nil {
		return nil, err
	}
	if err := inf.applyAttrs(view, kind, configured); err != nil {
		return nil, err
	}
	if err := view.applyConfiguredStates(configured.attrs); err != nil {
		return nil, err
	}
	if err := inf.bindNodeEvents(view, n); err != nil {
		return nil, err
	}
	view.configApplied = true

	if err := inf.buildChildren(view, kind, n); err != nil {
		return nil, err
	}
	if parent != nil {
		parent.AddView(view)
	}
	return view, nil
}

func configFromXMLNode(node *xmlNode) ViewConfig {
	config := ViewConfig{Attributes: make(Attributes)}
	if node == nil {
		return config
	}
	for _, attr := range node.attrs {
		if attr.name == "style" {
			config.Style = attr.value
			continue
		}
		if strings.HasPrefix(attr.name, "layout_") || isEventXMLAttribute(attr.name) {
			continue
		}
		config.Attributes[attr.name] = attr.value
	}
	return config
}

func (inf *inflater) buildChildren(view *View, kind viewKind, n *xmlNode) error {
	switch kind {
	case kindLinear:
		group := view.content.(*LinearLayout).ViewGroup
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group); err != nil {
				return err
			}
		}
	case kindFlex:
		group := view.content.(*FlexLayout).ViewGroup
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group); err != nil {
				return err
			}
		}
	case kindGrid:
		group := view.content.(*GridLayout).ViewGroup
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group); err != nil {
				return err
			}
		}
	case kindRadioGroup:
		group := view.content.(*RadioGroup)
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group.LinearLayout.ViewGroup); err != nil {
				return err
			}
		}
		group.normalizeChecked()
	case kindFrame:
		group := view.content.(*FrameLayout).ViewGroup
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group); err != nil {
				return err
			}
		}
	case kindScroll:
		if len(n.children) > 1 {
			return n.errorf("<ScrollView> accepts one child")
		}
		if len(n.children) == 1 {
			if _, err := inf.buildNode(n.children[0], view.content.(*ScrollView).ViewGroup); err != nil {
				return err
			}
		}
	case kindCustom:
		container, ok := view.content.(XMLViewContainer)
		if !ok {
			if len(n.children) != 0 {
				return n.errorf("<%s> cannot contain child elements", n.tag)
			}
			return nil
		}
		group := container.XMLContainer()
		if group == nil {
			return n.errorf("<%s> returned a nil child container", n.tag)
		}
		for _, child := range n.children {
			if _, err := inf.buildNode(child, group); err != nil {
				return err
			}
		}
	case kindTab:
		tabs := view.content.(*TabView)
		for _, child := range n.children {
			if child.tag != "Tab" {
				return child.errorf("<TabView> children must be <Tab>")
			}
			if len(child.children) != 1 {
				return child.errorf("<Tab> requires exactly one child view")
			}
			titleValue, ok := child.attr("title")
			if !ok {
				return child.errorf("<Tab> requires a title attribute")
			}
			title, err := inf.stringValue(titleValue)
			if err != nil {
				return child.errorf("title: %v", err)
			}
			for _, attr := range child.attrs {
				if attr.name != "title" {
					return child.errorf("unknown attribute %q on <Tab>", attr.name)
				}
			}
			content, err := inf.buildNode(child.children[0], nil)
			if err != nil {
				return err
			}
			tabs.AddTab(title, content)
		}
	default:
		if len(n.children) != 0 {
			return n.errorf("<%s> cannot contain child elements", n.tag)
		}
	}
	return nil
}

func (inf *inflater) buildInclude(n *xmlNode, parent *ViewGroup) (*View, error) {
	if len(n.children) != 0 {
		return nil, n.errorf("<include> cannot contain child elements")
	}
	if len(n.attrs) != 1 {
		return nil, n.errorf("<include> accepts only a layout attribute")
	}
	value, ok := n.attr("layout")
	if !ok {
		return nil, n.errorf("<include> needs a layout attribute")
	}
	name, err := inf.layoutName(value)
	if err != nil {
		return nil, n.errorf("%v", err)
	}
	root, ok := inf.res.layouts[name]
	if !ok {
		return nil, n.errorf("layout %q not found", name)
	}
	v, err := inf.buildLayout(name, root)
	if err != nil {
		return nil, err
	}
	if parent != nil {
		parent.AddView(v)
	}
	return v, nil
}

func (inf *inflater) newView(n *xmlNode) (*View, viewKind, error) {
	switch n.tag {
	case "LinearLayout":
		l := NewLinearLayout(inf.ctx, Horizontal)
		return l.View, kindLinear, nil
	case "FlexLayout":
		f := NewFlexLayout(inf.ctx)
		return f.View, kindFlex, nil
	case "GridLayout":
		g := NewGridLayout(inf.ctx)
		return g.View, kindGrid, nil
	case "RadioGroup":
		g := NewRadioGroup(inf.ctx, Vertical)
		return g.View, kindRadioGroup, nil
	case "FrameLayout":
		f := NewFrameLayout(inf.ctx)
		return f.View, kindFrame, nil
	case "ScrollView":
		s := NewScrollView(inf.ctx)
		return s.View, kindScroll, nil
	case "TextView":
		t := NewTextView(inf.ctx)
		return t.View, kindText, nil
	case "Button":
		b := NewButton(inf.ctx)
		return b.View, kindText, nil
	case "PrimaryButton":
		b := NewPrimaryButton(inf.ctx)
		return b.View, kindText, nil
	case "EditText":
		e := NewEditText(inf.ctx)
		return e.View, kindEdit, nil
	case "CheckBox":
		c := NewCheckBox(inf.ctx)
		return c.View, kindChoice, nil
	case "RadioButton":
		r := NewRadioButton(inf.ctx)
		return r.View, kindChoice, nil
	case "Spinner":
		s := NewSpinner(inf.ctx)
		return s.View, kindSpinner, nil
	case "ImageView":
		img := NewImageView(inf.ctx)
		return img.View, kindImage, nil
	case "TabView":
		tabs := NewTabView(inf.ctx)
		return tabs.View, kindTab, nil
	case "ComboBox":
		combo := NewComboBox(inf.ctx)
		return combo.View, kindCombo, nil
	case "Autocomplete":
		auto := NewAutocomplete(inf.ctx)
		return auto.View, kindAutocomplete, nil
	case "RichTextEditor":
		editor := NewRichTextEditor(inf.ctx)
		return editor.View, kindRichText, nil
	case "Markdown":
		markdown := NewMarkdownView(inf.ctx)
		return markdown.View, kindMarkdown, nil
	case "CodeEditor":
		editor := NewCodeEditor(inf.ctx)
		return editor.View, kindCode, nil
	case "DiffViewer":
		diff := NewDiffViewer(inf.ctx)
		return diff.View, kindDiff, nil
	case "SurfaceView":
		surface := NewSurfaceView(inf.ctx)
		return surface.View, kindSurface, nil
	case "View":
		return NewView(inf.ctx), kindView, nil
	default:
		if factory := lookupViewTag(n.tag); factory != nil {
			view, err := inf.customView(n, factory)
			if err != nil {
				return nil, 0, err
			}
			return view, kindCustom, nil
		}
		return nil, 0, n.errorf("unknown view tag <%s>", n.tag)
	}
}

func (inf *inflater) setID(view *View, name string, n *xmlNode) error {
	name = strings.TrimSpace(name)
	switch {
	case strings.HasPrefix(name, "@+id/"):
		name = strings.TrimPrefix(name, "@+id/")
	case strings.HasPrefix(name, "@id/"):
		name = strings.TrimPrefix(name, "@id/")
	default:
		return n.errorf("id must use @+id/name or @id/name, got %q", name)
	}
	if name == "" {
		return n.errorf("id cannot be empty")
	}
	if !validResourceName(name) {
		return n.errorf("invalid id %q", name)
	}
	id := ID(name)
	if prev, exists := inf.ids[id]; exists {
		return n.errorf("duplicate id %q (already used by %q)", name, prev)
	}
	inf.ids[id] = name
	view.SetID(id)
	return nil
}

func setInflatedText(view *View, kind viewKind, text string) bool {
	if view == nil {
		return false
	}
	switch kind {
	case kindCombo:
		view.content.(*ComboBox).SetText(text)
		return true
	case kindAutocomplete:
		view.content.(*Autocomplete).SetText(text)
		return true
	case kindRichText:
		view.content.(*RichTextEditor).SetText(text)
		return true
	case kindMarkdown:
		view.content.(*MarkdownView).SetMarkdown(text)
		return true
	case kindCode:
		view.content.(*CodeEditor).SetText(text)
		return true
	case kindDiff:
		view.content.(*DiffViewer).SetDiff(text)
		return true
	}
	switch content := view.content.(type) {
	case interface{ SetText(string) *TextView }:
		content.SetText(text)
	case *EditText:
		content.SetText(text)
	case interface{ SetText(string) *CheckBox }:
		content.SetText(text)
	case interface{ SetText(string) *RadioButton }:
		content.SetText(text)
	default:
		return false
	}
	return true
}

func inflatedCombo(view *View) *ComboBox {
	switch content := view.content.(type) {
	case *ComboBox:
		return content
	case *Autocomplete:
		return content.ComboBox
	default:
		return nil
	}
}
