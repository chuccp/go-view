package view

import (
	"fmt"
	"strconv"
	"strings"
)

// parseCustomShaderAttr parses a declarative shader attribute:
//
//	kind[:strength[:radius[:frequency[:phase[:#color]]]]], ...
//
// Operations are separated by ';' or ','. Invalid values are configuration
// errors rather than silently ignored.
func parseCustomShaderAttr(value string) (CustomShader, error) {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ';' || r == ','
	})
	var shader CustomShader
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		fields := strings.Split(part, ":")
		if len(fields) == 0 {
			continue
		}
		kind, err := ParseShaderKind(fields[0])
		if err != nil {
			return CustomShader{}, err
		}
		op := ShaderOperation{Kind: kind, Strength: 1, Radius: 4}
		parseNum := func(index int, target *float32) error {
			if index >= len(fields) {
				return nil
			}
			text := strings.TrimSpace(fields[index])
			if text == "" {
				return nil
			}
			v, err := strconv.ParseFloat(text, 32)
			if err != nil {
				return fmt.Errorf("invalid number %q", text)
			}
			*target = float32(v)
			return nil
		}
		if err := parseNum(1, &op.Strength); err != nil {
			return CustomShader{}, err
		}
		if err := parseNum(2, &op.Radius); err != nil {
			return CustomShader{}, err
		}
		if err := parseNum(3, &op.Frequency); err != nil {
			return CustomShader{}, err
		}
		if err := parseNum(4, &op.Phase); err != nil {
			return CustomShader{}, err
		}
		if len(fields) > 5 && strings.TrimSpace(fields[5]) != "" {
			color, err := parseHex(strings.TrimSpace(fields[5]))
			if err != nil {
				return CustomShader{}, err
			}
			op.Color = color
		}
		shader.Operations = append(shader.Operations, op)
	}
	norm := shader.Normalize()
	if len(norm.Operations) == 0 {
		return CustomShader{}, fmt.Errorf("expected at least one shader operation with strength > 0")
	}
	return norm, nil
}
