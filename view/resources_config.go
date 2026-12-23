package view

import (
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

type styleResource struct {
	name   string
	parent string
	items  []xmlAttr
	source string
}

type attributeResource struct {
	name    string
	formats map[string]bool
	enums   map[string]bool
}

type colorStateItem struct {
	states map[string]bool
	value  string
}

type colorStateList struct {
	name  string
	items []colorStateItem
}

func (r *Resources) addConfigValue(n *xmlNode) error {
	switch n.tag {
	case "style":
		return r.addStyle(n)
	case "attr":
		return r.addAttribute(n)
	case "declare-styleable":
		return r.addStyleable(n)
	default:
		return nil
	}
}

func (r *Resources) addStyle(n *xmlNode) error {
	name, ok := n.attr("name")
	if !ok || strings.TrimSpace(name) == "" {
		return n.errorf("<style> needs a non-empty name")
	}
	name = strings.TrimSpace(name)
	if !validResourceName(name) {
		return n.errorf("invalid style name %q", name)
	}
	if _, exists := r.styles[name]; exists {
		return n.errorf("duplicate style %q", name)
	}
	parent, _ := n.attr("parent")
	style := &styleResource{
		name: name, parent: strings.TrimSpace(parent), source: n.where(),
	}
	for _, child := range n.children {
		if child.tag != "item" {
			return child.errorf("<style> can only contain <item>")
		}
		itemName, ok := child.attr("name")
		if !ok || strings.TrimSpace(itemName) == "" {
			return child.errorf("<item> needs a non-empty name")
		}
		if len(child.children) != 0 {
			return child.errorf("<item> cannot contain child elements")
		}
		value := strings.TrimSpace(child.text)
		if value == "" {
			return child.errorf("<item> needs a value")
		}
		itemName = strings.TrimSpace(itemName)
		if strings.HasPrefix(itemName, "on") {
			return child.errorf("event attribute %q cannot appear in a style", itemName)
		}
		if strings.HasPrefix(itemName, "layout_") {
			return child.errorf("layout attribute %q cannot appear in a style", itemName)
		}
		style.items = append(style.items, xmlAttr{name: itemName, value: value})
	}
	r.styles[name] = style
	return nil
}

func (r *Resources) addAttribute(n *xmlNode) error {
	name, ok := n.attr("name")
	if !ok || strings.TrimSpace(name) == "" {
		return n.errorf("<attr> needs a non-empty name")
	}
	name = strings.TrimSpace(name)
	if !validResourceName(name) {
		return n.errorf("invalid attr name %q", name)
	}
	if _, exists := r.attributes[name]; exists {
		return n.errorf("duplicate attr %q", name)
	}
	resource, err := parseAttributeResource(n, name)
	if err != nil {
		return err
	}
	r.attributes[name] = resource
	return nil
}

func parseAttributeResource(n *xmlNode, name string) (attributeResource, error) {
	resource := attributeResource{name: name, formats: make(map[string]bool), enums: make(map[string]bool)}
	if format, ok := n.attr("format"); ok {
		for _, item := range strings.Split(format, "|") {
			item = strings.TrimSpace(item)
			switch item {
			case "reference", "string", "color", "dimension", "boolean", "integer", "float", "enum", "flags":
				resource.formats[item] = true
			case "":
			default:
				return attributeResource{}, n.errorf("unknown attr format %q", item)
			}
		}
	}
	for _, child := range n.children {
		if child.tag != "enum" && child.tag != "flag" {
			return attributeResource{}, child.errorf("<attr> can only contain <enum> or <flag>")
		}
		value, ok := child.attr("name")
		if !ok || strings.TrimSpace(value) == "" {
			return attributeResource{}, child.errorf("%s needs a name", child.tag)
		}
		resource.enums[strings.TrimSpace(value)] = true
		if child.tag == "enum" {
			resource.formats["enum"] = true
		} else {
			resource.formats["flags"] = true
		}
	}
	if len(resource.formats) == 0 {
		return attributeResource{}, n.errorf("attr %q needs format or enum values", name)
	}
	return resource, nil
}

func (r *Resources) addStyleable(n *xmlNode) error {
	for _, child := range n.children {
		if child.tag != "attr" {
			return child.errorf("<declare-styleable> can only contain <attr>")
		}
		name, ok := child.attr("name")
		if !ok || strings.TrimSpace(name) == "" {
			return child.errorf("styleable attr needs a name")
		}
		name = strings.TrimSpace(name)
		if existing, exists := r.attributes[name]; exists {
			if _, hasFormat := child.attr("format"); !hasFormat && len(child.children) == 0 {
				continue
			}
			// Android permits redeclaring an attr only when the formats agree.
			candidate, err := parseAttributeResource(child, name)
			if err != nil {
				return err
			}
			if !sameFormats(existing.formats, candidate.formats) {
				return child.errorf("attr %q has conflicting formats", name)
			}
			continue
		}
		resource, err := parseAttributeResource(child, name)
		if err != nil {
			return err
		}
		r.attributes[name] = resource
	}
	return nil
}

func sameFormats(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}

func (r *Resources) validateStyles() error {
	for _, style := range r.styles {
		if style.parent != "" {
			parent := strings.TrimPrefix(style.parent, "@style/")
			if r.styles[parent] == nil {
				return fmt.Errorf("view: resources: style %q parent %q not found", style.name, style.parent)
			}
		}
		for _, item := range style.items {
			attribute, ok := r.attributes[item.name]
			if !ok {
				return fmt.Errorf("view: resources: style %q item %q is not declared in attrs.xml", style.name, item.name)
			}
			if err := validateAttributeValue(r, attribute, item.value); err != nil {
				return fmt.Errorf("view: resources: style %q item %q value %q: %w", style.name, item.name, item.value, err)
			}
		}
	}
	for name := range r.styles {
		if _, err := r.styleAttributes(name); err != nil {
			return err
		}
	}
	for _, style := range r.nightStyles {
		parent := strings.TrimPrefix(style.parent, "@style/")
		if parent != "" && r.styles[parent] == nil && r.nightStyles[parent] == nil {
			return fmt.Errorf("view: resources: night style %q parent %q not found", style.name, parent)
		}
		for _, item := range style.items {
			attribute, ok := r.attributes[item.name]
			if !ok {
				return fmt.Errorf("view: resources: night style %q item %q is not declared in attrs.xml", style.name, item.name)
			}
			if err := validateAttributeValue(r, attribute, item.value); err != nil {
				return fmt.Errorf("view: resources: night style %q item %q value %q: %w", style.name, item.name, item.value, err)
			}
		}
		if _, err := r.styleAttributesMode(true, style.name); err != nil {
			return err
		}
	}
	return nil
}

func validateAttributeValue(r *Resources, attribute attributeResource, value string) error {
	value = strings.TrimSpace(value)
	if value == "@null" {
		return nil
	}
	if _, ok := parseThemeRef(value); ok {
		return nil
	}
	if typ, name, ok := parseRef(value); ok {
		if !attribute.formats["reference"] && !attribute.formats[typ] {
			return fmt.Errorf("resource type %q is not accepted", typ)
		}
		_ = name
		return nil
	}
	acceptLiteral := func(format string) bool { return attribute.formats[format] || attribute.formats["string"] }
	switch {
	case attribute.formats["color"] && strings.HasPrefix(value, "#"):
		if _, err := parseHex(value); err != nil {
			return err
		}
		return nil
	case attribute.formats["dimension"]:
		if attribute.name == "translationX" || attribute.name == "translationY" {
			trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(value, "dp"), "dip"))
			if _, err := strconv.ParseFloat(trimmed, 32); err == nil {
				return nil
			}
		}
		if _, err := parseLayoutDimen(value); err == nil {
			return nil
		}
	case attribute.formats["boolean"]:
		if _, err := parseBool(value); err == nil {
			return nil
		}
	case attribute.formats["integer"]:
		if _, err := strconv.Atoi(value); err == nil {
			return nil
		}
	case attribute.formats["float"]:
		if _, err := parseFloat(value); err == nil {
			return nil
		}
	case attribute.formats["enum"] || attribute.formats["flags"]:
		if attribute.formats["flags"] {
			for _, token := range strings.FieldsFunc(value, func(r rune) bool { return r == '|' }) {
				if !attribute.enums[strings.TrimSpace(token)] {
					return fmt.Errorf("unknown flag %q", token)
				}
			}
			return nil
		}
		if attribute.enums[value] {
			return nil
		}
		// Layout enums also accept match_parent/wrap_content.
		switch value {
		case "match_parent", "wrap_content":
			return nil
		}
	case acceptLiteral("string"):
		return nil
	}
	return fmt.Errorf("value does not match declared format")
}

func (r *Resources) validateStyleReferences(night bool) error {
	styles := r.styles
	if night {
		styles = r.nightStyles
	}
	for _, style := range styles {
		for _, item := range style.items {
			value := strings.TrimSpace(item.value)
			if _, ok := parseThemeRef(value); ok {
				continue
			}
			typ, name, ok := parseRef(value)
			if !ok {
				continue
			}
			switch typ {
			case "color":
				_, inValues := r.colorFor(name, night)
				if !inValues && r.colorLists[name] == nil {
					return fmt.Errorf("view: resources: style %q references missing color %q", style.name, name)
				}
			case "dimen":
				if _, exists := r.dimenFor(name, night); !exists {
					return fmt.Errorf("view: resources: style %q references missing dimen %q", style.name, name)
				}
			case "string":
				if _, exists := r.stringFor(name, night); !exists {
					return fmt.Errorf("view: resources: style %q references missing string %q", style.name, name)
				}
			case "drawable":
				if _, exists := r.drawables[name]; !exists {
					return fmt.Errorf("view: resources: style %q references missing drawable %q", style.name, name)
				}
			case "filter":
				if _, exists := r.filters[name]; !exists {
					return fmt.Errorf("view: resources: style %q references missing filter %q", style.name, name)
				}
			case "style":
				if r.styles[name] == nil && r.nightStyles[name] == nil {
					return fmt.Errorf("view: resources: style %q references missing style %q", style.name, name)
				}
			}
		}
	}
	return nil
}

func (r *Resources) styleAttributes(name string) ([]xmlAttr, error) {
	return r.styleAttributesMode(false, name)
}

func (r *Resources) styleAttributesMode(dark bool, name string) ([]xmlAttr, error) {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "@style/")
	if name == "" {
		return nil, nil
	}
	stack := make([]string, 0, 4)
	visiting := make(map[string]bool)
	var resolve func(string) ([]xmlAttr, error)
	resolve = func(current string) ([]xmlAttr, error) {
		if visiting[current] {
			return nil, fmt.Errorf("view: resources: style parent cycle: %s", strings.Join(append(stack, current), " -> "))
		}
		style := r.styles[current]
		if dark && r.nightStyles[current] != nil {
			style = r.nightStyles[current]
		}
		if style == nil {
			return nil, fmt.Errorf("view: resources: style %q not found", current)
		}
		visiting[current] = true
		stack = append(stack, current)
		defer func() {
			delete(visiting, current)
			stack = stack[:len(stack)-1]
		}()
		var out []xmlAttr
		if style.parent != "" {
			parentAttrs, err := resolve(strings.TrimPrefix(style.parent, "@style/"))
			if err != nil {
				return nil, err
			}
			out = append(out, parentAttrs...)
		}
		out = append(out, style.items...)
		return out, nil
	}
	return resolve(name)
}

func (r *Resources) defaultStyleFor(tag, themeStyle string, dark bool) ([]xmlAttr, string, error) {
	if strings.TrimSpace(themeStyle) == "" {
		return nil, "", nil
	}
	defAttr := map[string]string{
		"View":           "viewStyle",
		"LinearLayout":   "linearLayoutStyle",
		"FrameLayout":    "frameLayoutStyle",
		"FlexLayout":     "flexLayoutStyle",
		"GridLayout":     "gridLayoutStyle",
		"ScrollView":     "scrollViewStyle",
		"TextView":       "textViewStyle",
		"Button":         "buttonStyle",
		"PrimaryButton":  "buttonStyle",
		"EditText":       "editTextStyle",
		"CheckBox":       "checkBoxStyle",
		"RadioButton":    "radioButtonStyle",
		"RadioGroup":     "radioGroupStyle",
		"Spinner":        "spinnerStyle",
		"ImageView":      "imageViewStyle",
		"TableView":      "tableStyle",
		"TreeView":       "treeViewStyle",
		"TabView":        "tabStyle",
		"ComboBox":       "comboBoxStyle",
		"Autocomplete":   "autoCompleteStyle",
		"RichTextEditor": "richTextStyle",
		"Markdown":       "markdownStyle",
		"CodeEditor":     "codeEditorStyle",
		"DiffViewer":     "diffViewerStyle",
		"SurfaceView":    "surfaceViewStyle",
		"Dialog":         "dialogStyle",
		"Scrollbar":      "scrollbarStyle",
		"Card":           "cardStyle",
	}[tag]
	if defAttr == "" {
		return nil, "", nil
	}
	themeAttrs, err := r.styleAttributesMode(dark, themeStyle)
	if err != nil {
		return nil, "", err
	}
	styleRef := ""
	for _, attr := range themeAttrs {
		if attr.name == defAttr {
			styleRef = attr.value
		}
	}
	if styleRef == "" {
		return nil, "", nil
	}
	attrs, err := r.styleAttributesMode(dark, styleRef)
	if err != nil {
		return nil, "", err
	}
	return attrs, strings.TrimPrefix(styleRef, "@style/"), nil
}

func (r *Resources) loadColorStateLists() error {
	files, err := xmlFiles(r.fsys, "color")
	if err != nil {
		return err
	}
	for _, path := range files {
		name := strings.TrimSuffix(pathBase(path), ".xml")
		if _, exists := r.colorLists[name]; exists {
			return fmt.Errorf("view: resources: duplicate color state list %q", name)
		}
		data, err := fs.ReadFile(r.fsys, path)
		if err != nil {
			return fmt.Errorf("view: resources: %s: %w", path, err)
		}
		root, err := parseXMLTree(data, path)
		if err != nil {
			return err
		}
		if root.tag != "selector" {
			return root.errorf("color resource must use <selector>")
		}
		list := &colorStateList{name: name}
		for _, item := range root.children {
			if item.tag != "item" {
				return item.errorf("<selector> can only contain <item>")
			}
			colorValue, ok := item.attr("color")
			if !ok {
				return item.errorf("selector item needs a color attribute")
			}
			states := make(map[string]bool)
			for _, attr := range item.attrs {
				if strings.HasPrefix(attr.name, "state_") {
					stateValue, err := parseBool(attr.value)
					if err != nil {
						return item.errorf("%s: %v", attr.name, err)
					}
					states[strings.TrimPrefix(attr.name, "state_")] = stateValue
				}
			}
			list.items = append(list.items, colorStateItem{
				states: states, value: strings.TrimSpace(colorValue),
			})
		}
		if len(list.items) == 0 {
			return root.errorf("color selector needs at least one item")
		}
		last := list.items[len(list.items)-1]
		if len(last.states) != 0 {
			return root.errorf("last color selector item must be the default item")
		}
		r.colorLists[name] = list
	}
	return nil
}

func (r *Resources) loadAnimators() error {
	for _, dir := range []string{"animator", "anim"} {
		files, err := xmlFiles(r.fsys, dir)
		if err != nil {
			return err
		}
		for _, path := range files {
			name := strings.TrimSuffix(pathBase(path), ".xml")
			key := dir + "/" + name
			if _, exists := r.animators[key]; exists {
				return fmt.Errorf("view: resources: duplicate animator %q", key)
			}
			data, err := fs.ReadFile(r.fsys, path)
			if err != nil {
				return fmt.Errorf("view: resources: %s: %w", path, err)
			}
			root, err := parseXMLTree(data, path)
			if err != nil {
				return err
			}
			r.animators[key] = root
		}
	}
	return nil
}
