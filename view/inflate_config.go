package view

import (
	"fmt"
	"strings"
)

func (inf *inflater) nodeWithStyle(n *xmlNode) (*xmlNode, error) {
	dark := inf.ctx.Theme().Dark
	style, hasStyle := n.attr("style")
	if !hasStyle {
		if provider, ok := inf.ctx.(ThemeStyleProvider); ok {
			defaultAttrs, _, err := inf.res.defaultStyleFor(n.tag, provider.ThemeStyleName(), dark)
			if err != nil {
				return nil, n.errorf("default style: %v", err)
			}
			if len(defaultAttrs) > 0 {
				merged := *n
				merged.attrs = append([]xmlAttr(nil), defaultAttrs...)
				merged.attrs = append(merged.attrs, n.attrs...)
				expanded, err := inf.expandTextAppearance(merged.attrs, dark)
				if err != nil {
					return nil, n.errorf("textAppearance: %v", err)
				}
				merged.attrs = expanded
				return &merged, nil
			}
		}
		return n, nil
	}
	styleAttrs, err := inf.res.styleAttributesMode(dark, style)
	if err != nil {
		return nil, n.errorf("style: %v", err)
	}
	merged := *n
	merged.attrs = append([]xmlAttr(nil), styleAttrs...)
	for _, attr := range n.attrs {
		if attr.name != "style" {
			merged.attrs = append(merged.attrs, attr)
		}
	}
	expanded, err := inf.expandTextAppearance(merged.attrs, dark)
	if err != nil {
		return nil, n.errorf("textAppearance: %v", err)
	}
	merged.attrs = expanded
	return &merged, nil
}

func (inf *inflater) expandTextAppearance(attrs []xmlAttr, dark bool) ([]xmlAttr, error) {
	appearance := make([]xmlAttr, 0, len(attrs))
	normal := make([]xmlAttr, 0, len(attrs))
	stack := make(map[string]bool)
	var appendAttrs func([]xmlAttr) error
	appendAttrs = func(input []xmlAttr) error {
		for _, attr := range input {
			if attr.name != "textAppearance" {
				normal = append(normal, attr)
				continue
			}
			name := strings.TrimSpace(attr.value)
			name = strings.TrimPrefix(name, "@style/")
			if name == "" {
				return fmt.Errorf("empty text appearance reference")
			}
			if stack[name] {
				return fmt.Errorf("text appearance cycle at %q", name)
			}
			styleAttrs, err := inf.res.styleAttributesMode(dark, name)
			if err != nil {
				return err
			}
			stack[name] = true
			before := len(normal)
			err = appendAttrs(styleAttrs)
			delete(stack, name)
			if err != nil {
				return err
			}
			appearance = append(appearance, normal[before:]...)
			normal = normal[:before]
		}
		return nil
	}
	if err := appendAttrs(attrs); err != nil {
		return nil, err
	}
	return append(appearance, normal...), nil
}

func (inf *inflater) bindNodeEvents(view *View, n *xmlNode) error {
	if view == nil || n == nil {
		return nil
	}
	eventConfig := EventConfig{}
	set := func(name string, destination *EventAction) error {
		value, ok := n.attr(name)
		if !ok {
			return nil
		}
		if value == "" {
			return n.errorf("%s cannot be empty", name)
		}
		*destination = Action(value)
		return nil
	}
	if err := set("onClick", &eventConfig.Click); err != nil {
		return err
	}
	if err := set("onLongClick", &eventConfig.LongClick); err != nil {
		return err
	}
	if err := set("onDoubleClick", &eventConfig.DoubleClick); err != nil {
		return err
	}
	if err := set("onContextMenu", &eventConfig.ContextMenu); err != nil {
		return err
	}
	if err := set("onValueChanged", &eventConfig.ValueChanged); err != nil {
		return err
	}
	if err := set("onSubmit", &eventConfig.Submit); err != nil {
		return err
	}
	if err := set("onFocusChanged", &eventConfig.FocusChanged); err != nil {
		return err
	}
	if err := view.applyEventConfig(eventConfig); err != nil {
		return n.errorf("%v", err)
	}
	return nil
}
