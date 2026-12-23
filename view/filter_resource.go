package view

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (r *Resources) addFilterValue(node *xmlNode) error {
	if node == nil || node.tag != "filter" {
		return fmt.Errorf("view: filter resource has an invalid root")
	}
	name, ok := node.attr("name")
	name = strings.TrimSpace(name)
	if !ok || name == "" || len(node.attrs) != 1 {
		return node.errorf("<filter> requires exactly one non-empty name attribute")
	}
	if !validResourceName(name) {
		return node.errorf("invalid filter resource name %q", name)
	}
	if strings.TrimSpace(node.text) != "" {
		return node.errorf("<filter> cannot contain text")
	}
	if len(node.children) == 0 {
		return node.errorf("<filter> requires at least one operation")
	}
	operations, err := parseFilterOperations(node)
	if err != nil {
		return err
	}
	if _, exists := r.filters[name]; exists {
		return node.errorf("duplicate filter resource %q", name)
	}
	r.filters[name] = operations
	return nil
}

func parseFilterOperations(container *xmlNode) ([]Filter, error) {
	if container == nil {
		return nil, fmt.Errorf("view: nil filter container")
	}
	if strings.TrimSpace(container.text) != "" {
		return nil, container.errorf("<%s> cannot contain text outside operations", container.tag)
	}
	operations := make([]Filter, 0, len(container.children))
	for _, child := range container.children {
		operation, err := parseFilterOperation(child)
		if err != nil {
			return nil, err
		}
		operations = append(operations, operation)
	}
	return operations, nil
}

func parseFilterOperation(node *xmlNode) (Filter, error) {
	if node == nil {
		return Filter{}, fmt.Errorf("view: nil filter operation")
	}
	if len(node.children) != 0 || strings.TrimSpace(node.text) != "" {
		return Filter{}, node.errorf("<%s> must be an empty filter operation", node.tag)
	}
	value := func(attribute string) (float32, error) {
		if len(node.attrs) != 1 || node.attrs[0].name != attribute {
			return 0, node.errorf("<%s> requires exactly one %s attribute", node.tag, attribute)
		}
		parsed, err := parseFloat(node.attrs[0].value)
		if err != nil {
			return 0, node.errorf("%s: %v", attribute, err)
		}
		return parsed, nil
	}
	amount := func(minimum float32) (float32, error) {
		parsed, err := value("amount")
		if err != nil {
			return 0, err
		}
		if parsed < minimum || parsed > 1 {
			return 0, node.errorf("amount must be from %v to 1, got %v", minimum, parsed)
		}
		return parsed, nil
	}
	var operation Filter
	var err error
	switch node.tag {
	case "blur":
		if len(node.attrs) != 1 || node.attrs[0].name != "radius" {
			return Filter{}, node.errorf("<blur> requires exactly one radius attribute")
		}
		operation.Blur, err = parseValueDimen(node.attrs[0].value)
		if err != nil {
			return Filter{}, node.errorf("radius: %v", err)
		}
	case "brightness":
		operation.Brightness, err = amount(-1)
	case "contrast":
		operation.Contrast, err = amount(-1)
	case "saturation":
		operation.Saturation, err = amount(-1)
	case "grayscale":
		operation.Grayscale, err = amount(0)
	case "sepia":
		operation.Sepia, err = amount(0)
	case "hueRotate":
		operation.HueRotate, err = value("degrees")
	default:
		return Filter{}, node.errorf("unknown filter operation <%s>", node.tag)
	}
	if err != nil {
		return Filter{}, err
	}
	return operation, nil
}

// parseFilterList parses the retained inline form:
//
//	blur:6dp;brightness:0.1;grayscale:0.4;hueRotate:30
//
// The value is parsed only while inflating and is never interpreted per frame.
func parseFilterList(value string) ([]Filter, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "@null" {
		return nil, nil
	}
	parts := strings.Split(value, ";")
	operations := make([]Filter, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		pair := strings.SplitN(part, ":", 2)
		if len(pair) != 2 || strings.TrimSpace(pair[0]) == "" || strings.TrimSpace(pair[1]) == "" {
			return nil, fmt.Errorf("invalid filter operation %q", part)
		}
		name := strings.ToLower(strings.TrimSpace(pair[0]))
		raw := strings.TrimSpace(pair[1])
		node := &xmlNode{}
		switch name {
		case "blur":
			node.tag = "blur"
			node.attrs = []xmlAttr{{name: "radius", value: raw}}
		case "brightness":
			node.tag = "brightness"
			node.attrs = []xmlAttr{{name: "amount", value: raw}}
		case "contrast":
			node.tag = "contrast"
			node.attrs = []xmlAttr{{name: "amount", value: raw}}
		case "saturation":
			node.tag = "saturation"
			node.attrs = []xmlAttr{{name: "amount", value: raw}}
		case "grayscale":
			node.tag = "grayscale"
			node.attrs = []xmlAttr{{name: "amount", value: raw}}
		case "sepia":
			node.tag = "sepia"
			node.attrs = []xmlAttr{{name: "amount", value: raw}}
		case "huerotate":
			node.tag = "hueRotate"
			node.attrs = []xmlAttr{{name: "degrees", value: raw}}
		default:
			return nil, fmt.Errorf("unknown filter operation %q", strings.TrimSpace(pair[0]))
		}
		operation, err := parseFilterOperation(node)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", node.tag, err)
		}
		operations = append(operations, operation)
	}
	return operations, nil
}

func formatFilterList(filters []Filter) string {
	parts := make([]string, 0, len(filters)*3)
	number := func(value float32) string {
		return strconv.FormatFloat(float64(value), 'g', -1, 32)
	}
	for _, filter := range filters {
		filter = filter.Normalize()
		if filter.Blur > 0 {
			parts = append(parts, "blur:"+number(filter.Blur)+"dp")
		}
		if filter.Brightness != 0 {
			parts = append(parts, "brightness:"+number(filter.Brightness))
		}
		if filter.Contrast != 0 {
			parts = append(parts, "contrast:"+number(filter.Contrast))
		}
		if filter.Saturation != 0 {
			parts = append(parts, "saturation:"+number(filter.Saturation))
		}
		if filter.Grayscale > 0 {
			parts = append(parts, "grayscale:"+number(filter.Grayscale))
		}
		if filter.Sepia > 0 {
			parts = append(parts, "sepia:"+number(filter.Sepia))
		}
		if filter.HueRotate != 0 {
			parts = append(parts, "hueRotate:"+number(filter.HueRotate))
		}
	}
	return strings.Join(parts, ";")
}

func (r *Resources) parseSurfaceFilter(node *xmlNode) ([]Filter, error) {
	if node == nil {
		return nil, fmt.Errorf("view: nil surface filter")
	}
	reference := strings.TrimSpace(node.attrValue("ref"))
	if reference != "" {
		if len(node.attrs) != 1 || len(node.children) != 0 || strings.TrimSpace(node.text) != "" {
			return nil, node.errorf("<%s> cannot mix ref with inline operations", node.tag)
		}
		typ, name, ok := parseRef(reference)
		if !ok || typ != "filter" {
			return nil, node.errorf("ref must use @filter/name, got %q", reference)
		}
		operations, exists := r.Filter(name)
		if !exists {
			return nil, node.errorf("filter resource %q not found", name)
		}
		return operations, nil
	}
	if len(node.attrs) != 0 {
		return nil, node.errorf("<%s> accepts only a ref attribute or child operations", node.tag)
	}
	operations, err := parseFilterOperations(node)
	if err != nil {
		return nil, err
	}
	if len(operations) == 0 {
		return nil, node.errorf("<%s> requires ref or at least one operation", node.tag)
	}
	return operations, nil
}

// Filter returns a copied ordered filter list by resource name.
func (r *Resources) Filter(name string) ([]Filter, bool) {
	if r == nil {
		return nil, false
	}
	operations, ok := r.filters[name]
	if !ok {
		return nil, false
	}
	return append([]Filter(nil), operations...), true
}

// FilterNames returns loaded filter resource names in sorted order.
func (r *Resources) FilterNames() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.filters))
	for name := range r.filters {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
