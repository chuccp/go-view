package material

import "github.com/chuccp/go-view/view"

// TextRole selects a reusable Material typography role.
type TextRole uint8

const (
	LabelLarge TextRole = iota
	BodyMedium
	BodyLarge
	TitleMedium
	TitleLarge
	HeadlineSmall
)

type textStyleProvider struct {
	role TextRole
}

// NewText creates text with a Material typography role.
func NewText(ctx view.Context, text string, role TextRole) *view.TextView {
	textView := view.NewTextView(ctx, text)
	StyleText(textView, role)
	return textView
}

// StyleText applies a typography role and semantic on-surface color.
func StyleText(textView *view.TextView, role TextRole) *view.TextView {
	if textView == nil {
		return nil
	}
	token := typeRoleOf(textView.Theme(), role)
	textView.SetTextSize(token.Size)
	textView.SetBold(token.Bold)
	textView.SetStateStyleProvider(textStyleProvider{role: role})
	return textView
}

func (p textStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	text := colors.OnSurface
	if p.role == LabelLarge || p.role == BodyMedium {
		text = colors.OnSurfaceVariant
	}
	style := view.SurfaceStyle{Fill: view.Transparent, Text: text}
	disabled := style
	disabled.Text = text.Alpha(0.38)
	return &view.StateStyleSet{
		Normal: style, Hover: style, Focused: style, Pressed: style,
		Disabled: disabled,
	}
}

func typeRoleOf(theme *view.Theme, role TextRole) view.TypeRole {
	scale := theme.Type
	if scale.LabelLarge.Size <= 0 {
		scale = Light().Type
	}
	switch role {
	case LabelLarge:
		return scale.LabelLarge
	case BodyLarge:
		return scale.BodyLarge
	case TitleMedium:
		return scale.TitleMedium
	case TitleLarge:
		return scale.TitleLarge
	case HeadlineSmall:
		return scale.HeadlineSmall
	default:
		return scale.BodyMedium
	}
}
