package view

// TextInteraction is implemented by controls whose text or image content can
// be selected.
type TextInteraction interface {
	SetSelectable(bool) ViewRef
	IsSelectable() bool
}

// TextInteractionConfig configures selectable text or image content.
// Cursors are a general View capability and are set with View.SetCursor.
type TextInteractionConfig struct {
	Selectable bool
}

// ApplyTextInteractionConfig applies selectable-content settings to a control.
func ApplyTextInteractionConfig(target ViewRef, config TextInteractionConfig) bool {
	interaction, ok := target.(TextInteraction)
	if !ok {
		return false
	}
	interaction.SetSelectable(config.Selectable)
	return true
}

var _ TextInteraction = (*TextView)(nil)
var _ TextInteraction = (*MarkdownView)(nil)
var _ TextInteraction = (*Button)(nil)
