package view

import "strings"

type configuredStateStyleProvider struct {
	attrs []xmlAttr
}

func (p *configuredStateStyleProvider) ResolveStateStyle(v *View, theme *Theme) *StateStyleSet {
	if v == nil {
		return nil
	}
	resolve := func(states map[string]bool) SurfaceStyle {
		style := SurfaceStyle{
			Fill:        v.bg,
			Text:        v.textColor,
			Border:      v.borderColor,
			BorderWidth: v.borderWidth,
			Radius:      v.radius,
			Elevation:   v.resolvedElevation(),
		}
		if style.Text.A == 0 {
			style.Text = theme.text()
		}
		if color, ok := resolveConfiguredColor(v, p.attrs, "background", states); ok {
			style.Fill = color
		}
		if color, ok := resolveConfiguredColor(v, p.attrs, "textColor", states); ok {
			style.Text = color
		}
		if color, ok := resolveConfiguredColor(v, p.attrs, "borderColor", states); ok {
			style.Border = color
		}
		if dimension, ok := resolveConfiguredDimension(v, p.attrs, "borderWidth"); ok {
			style.BorderWidth = dimension
		}
		if dimension, ok := resolveConfiguredDimension(v, p.attrs, "radius"); ok {
			style.Radius = dimension
		}
		if dimension, ok := resolveConfiguredDimension(v, p.attrs, "elevation"); ok {
			style.Elevation = dimension
		}
		return style
	}
	return &StateStyleSet{
		Normal:     resolve(map[string]bool{"enabled": true}),
		Hover:      resolve(map[string]bool{"enabled": true, "hovered": true}),
		Focused:    resolve(map[string]bool{"enabled": true, "focused": true}),
		Pressed:    resolve(map[string]bool{"enabled": true, "pressed": true}),
		Disabled:   resolve(map[string]bool{"enabled": false}),
		Selected:   resolve(map[string]bool{"enabled": true, "selected": true}),
		Invalid:    resolve(map[string]bool{"enabled": true, "invalid": true}),
		ReadOnly:   resolve(map[string]bool{"enabled": true, "read_only": true}),
		Loading:    resolve(map[string]bool{"enabled": true, "loading": true}),
		Layer:      theme.Colors.OnSurface,
		Opacity:    theme.Opacity,
		Transition: theme.Motion.Short,
	}
}

func (v *View) applyConfiguredStates(attrs []xmlAttr) error {
	if v == nil {
		return nil
	}
	hasVisualConfig := false
	for _, name := range []string{
		"background", "textColor", "borderColor", "borderWidth", "radius", "elevation",
	} {
		if configuredValue(attrs, name) != "" {
			hasVisualConfig = true
			break
		}
	}
	if !hasVisualConfig {
		if v.configState {
			v.ClearStateStyle()
			v.configState = false
		}
		return nil
	}
	provider := &configuredStateStyleProvider{attrs: append([]xmlAttr(nil), attrs...)}
	_ = provider.ResolveStateStyle(v, v.Theme())
	v.SetStateStyleProvider(provider)
	v.configState = true
	return nil
}

func configuredValue(attrs []xmlAttr, name string) string {
	value := ""
	for _, attr := range attrs {
		if attr.name == name {
			value = strings.TrimSpace(attr.value)
		}
	}
	return value
}

func resolveConfiguredColor(v *View, attrs []xmlAttr, name string, states map[string]bool) (Color, bool) {
	value := configuredValue(attrs, name)
	if value == "" {
		return Color{}, false
	}
	if strings.HasPrefix(value, "@color/") && v.Resources() != nil {
		resource := strings.TrimPrefix(value, "@color/")
		if list := v.Resources().colorLists[resource]; list != nil {
			color, err := list.resolve(v.Context(), v.Resources(), states)
			if err == nil {
				return color, true
			}
		}
	}
	inf := &inflater{res: v.Resources(), ctx: v.Context()}
	color, err := inf.color(value)
	if err != nil {
		return Color{}, false
	}
	return color, true
}

func resolveConfiguredDimension(v *View, attrs []xmlAttr, name string) (float32, bool) {
	value := configuredValue(attrs, name)
	if value == "" {
		return 0, false
	}
	inf := &inflater{res: v.Resources(), ctx: v.Context()}
	dimension, err := inf.dimen(value)
	if err != nil {
		return 0, false
	}
	return dimension, true
}
