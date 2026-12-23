package view

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func parseThemeRef(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "?attr/") {
		return "", false
	}
	name := strings.TrimPrefix(value, "?attr/")
	return name, name != ""
}

func themeColor(ctx Context, name string) (Color, bool) {
	theme := themeOf(ctx)
	colors := theme.Colors
	switch name {
	case "colorPrimary":
		return colors.Primary, true
	case "colorOnPrimary":
		return colors.OnPrimary, true
	case "colorPrimaryContainer":
		return colors.PrimaryContainer, true
	case "colorOnPrimaryContainer":
		return colors.OnPrimaryContainer, true
	case "colorSecondary":
		return colors.Secondary, true
	case "colorOnSecondary":
		return colors.OnSecondary, true
	case "colorError":
		return colors.Error, true
	case "colorOnError":
		return colors.OnError, true
	case "colorErrorContainer":
		return colors.ErrorContainer, true
	case "colorOnErrorContainer":
		return colors.OnErrorContainer, true
	case "colorBackground":
		return theme.Background, true
	case "colorSurface":
		return colors.Surface, true
	case "colorSurfaceContainer":
		return theme.Surface, true
	case "colorOnSurface":
		return colors.OnSurface, true
	case "colorOnSurfaceVariant":
		return colors.OnSurfaceVariant, true
	case "colorOutline":
		return colors.Outline, true
	case "colorOutlineVariant":
		return colors.OutlineVariant, true
	case "colorOnPrimaryDisabled":
		return colors.OnPrimary.Alpha(0.55), true
	case "colorOnPrimaryPressed":
		return colors.OnPrimary.Alpha(0.82), true
	case "colorOnPrimaryFocused":
		return colors.OnPrimary.Alpha(0.92), true
	default:
		return Color{}, false
	}
}

func themeDimension(ctx Context, name string) (float32, bool) {
	theme := themeOf(ctx)
	switch name {
	case "shapeCornerExtraSmall":
		return theme.Shapes.XS, true
	case "shapeCornerSmall":
		return theme.Shapes.S, true
	case "shapeCornerMedium":
		return theme.Shapes.M, true
	case "shapeCornerLarge":
		return theme.Shapes.L, true
	case "shapeCornerExtraLarge":
		return theme.Shapes.XL, true
	case "textSizeLabel":
		return theme.Type.LabelLarge.Size, true
	case "textSizeBody":
		return theme.Type.BodyMedium.Size, true
	case "textSizeTitle":
		return theme.Type.TitleMedium.Size, true
	case "textSizeHeadline":
		return theme.Type.HeadlineSmall.Size, true
	default:
		return 0, false
	}
}

func themeDurationMillis(ctx Context, name string) (int, bool) {
	motion := themeOf(ctx).Motion
	var duration time.Duration
	switch name {
	case "motionShort":
		duration = motion.Short
	case "motionMedium":
		duration = motion.Medium
	case "motionLong":
		duration = motion.Long
	default:
		return 0, false
	}
	return int(duration / time.Millisecond), true
}

func resolveThemeValue(ctx Context, value string) (string, error) {
	name, ok := parseThemeRef(value)
	if !ok {
		return value, nil
	}
	if color, ok := themeColor(ctx, name); ok {
		return fmt.Sprintf("#%02X%02X%02X%02X", color.A, color.R, color.G, color.B), nil
	}
	if dimension, ok := themeDimension(ctx, name); ok {
		return strconv.FormatFloat(float64(dimension), 'f', -1, 32) + "dp", nil
	}
	if duration, ok := themeDurationMillis(ctx, name); ok {
		return strconv.Itoa(duration), nil
	}
	return "", fmt.Errorf("theme attr %q is not defined", name)
}

func (l *colorStateList) resolve(ctx Context, resources *Resources, states map[string]bool) (Color, error) {
	if l == nil {
		return Transparent, fmt.Errorf("nil color state list")
	}
	for _, item := range l.items {
		matches := true
		for name, expected := range item.states {
			if states[name] != expected {
				matches = false
				break
			}
		}
		if matches {
			inf := &inflater{res: resources, ctx: ctx}
			color, err := inf.color(item.value)
			if err != nil {
				return Color{}, err
			}
			return color, nil
		}
	}
	return Transparent, fmt.Errorf("color state list has no matching item")
}
