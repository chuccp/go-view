package view

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

func (r *Resources) loadContainerRules() error {
	files, err := xmlFiles(r.fsys, "responsive")
	if err != nil {
		return err
	}
	for _, path := range files {
		name := strings.TrimSuffix(pathBase(path), ".xml")
		if _, exists := r.containerRules[name]; exists {
			return fmt.Errorf(
				"view: resources: duplicate container rule set %q",
				name,
			)
		}
		data, err := fs.ReadFile(r.fsys, path)
		if err != nil {
			return fmt.Errorf("view: resources: %s: %w", path, err)
		}
		root, err := parseXMLTree(data, path)
		if err != nil {
			return err
		}
		if root.tag != "rules" {
			return root.errorf("container rules must use <rules>")
		}
		set := &ContainerResponsiveRuleSet{}
		hasDefault := false
		for _, child := range root.children {
			rule, err := parseContainerRule(child)
			if err != nil {
				return err
			}
			switch child.tag {
			case "default":
				if hasDefault {
					return child.errorf("container rules can only contain one <default>")
				}
				set.Default = rule
				hasDefault = true
			case "rule":
				if rule.MinWidth == 0 && rule.MaxWidth == 0 &&
					rule.MinHeight == 0 && rule.MaxHeight == 0 {
					return child.errorf("container <rule> needs a width or height bound")
				}
				if rule.MinWidth > 0 && rule.MaxWidth > 0 &&
					rule.MinWidth > rule.MaxWidth {
					return child.errorf("container rule minWidth exceeds maxWidth")
				}
				if rule.MinHeight > 0 && rule.MaxHeight > 0 &&
					rule.MinHeight > rule.MaxHeight {
					return child.errorf("container rule minHeight exceeds maxHeight")
				}
				set.Rules = append(set.Rules, rule)
			default:
				return child.errorf(
					"<rules> can only contain <rule> or <default>",
				)
			}
		}
		if !hasDefault {
			return root.errorf("container rules need an explicit <default>")
		}
		checkStyle := func(rule ContainerResponsiveRule) error {
			if rule.Style == "" {
				return nil
			}
			name := strings.TrimPrefix(rule.Style, "@style/")
			if r.styles[name] == nil && r.nightStyles[name] == nil {
				return root.errorf(
					"container rule style %q not found",
					rule.Style,
				)
			}
			return nil
		}
		if err := checkStyle(set.Default); err != nil {
			return err
		}
		for _, rule := range set.Rules {
			if err := checkStyle(rule); err != nil {
				return err
			}
		}
		r.containerRules[name] = set
	}
	return nil
}

func parseContainerRule(node *xmlNode) (ContainerResponsiveRule, error) {
	rule := ContainerResponsiveRule{Attributes: make(Attributes)}
	for _, attr := range node.attrs {
		switch attr.name {
		case "minWidth", "maxWidth", "minHeight", "maxHeight":
			value, err := parseValueDimen(attr.value)
			if err != nil {
				return ContainerResponsiveRule{}, node.errorf(
					"%s: %v", attr.name, err,
				)
			}
			switch attr.name {
			case "minWidth":
				rule.MinWidth = value
			case "maxWidth":
				rule.MaxWidth = value
			case "minHeight":
				rule.MinHeight = value
			case "maxHeight":
				rule.MaxHeight = value
			}
		case "style":
			rule.Style = strings.TrimSpace(attr.value)
		default:
			if !isContainerRuleAttribute(attr.name) {
				return ContainerResponsiveRule{}, node.errorf(
					"unsupported container rule attribute %q",
					attr.name,
				)
			}
			rule.Attributes[attr.name] = strings.TrimSpace(attr.value)
		}
	}
	if len(node.children) != 0 {
		return ContainerResponsiveRule{}, node.errorf(
			"container rules cannot contain child elements",
		)
	}
	return rule, nil
}

// ContainerResponsiveRuleSet returns an immutable rule set loaded from
// responsive/<name>.xml.
func (r *Resources) ContainerResponsiveRuleSet(
	name string,
) (*ContainerResponsiveRuleSet, error) {
	if r == nil {
		return nil, errors.New("view: resources: nil Resources")
	}
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "@responsive/")
	rules := r.containerRules[name]
	if rules == nil {
		return nil, fmt.Errorf(
			"view: container rule set %q not found",
			name,
		)
	}
	return rules, nil
}
