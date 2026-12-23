package view

import "testing"

func TestCommonTextInteractionConfigAppliesToTextControls(t *testing.T) {
	ctx := &testContext{}
	text := NewTextView(ctx, "文本")
	markdown := NewMarkdownView(ctx).SetMarkdown("Markdown 文本")
	button := NewButton(ctx, "按钮")

	for _, target := range []ViewRef{text, markdown, button} {
		interaction, ok := target.(TextInteraction)
		if !ok {
			t.Fatalf("%T does not implement TextInteraction", target)
		}
		if !ApplyTextInteractionConfig(target, TextInteractionConfig{
			Selectable: false,
		}) {
			t.Fatalf("%T configuration was not applied", target)
		}
		if interaction.IsSelectable() {
			t.Fatalf("%T remained selectable", target)
		}
		if cursor := target.BaseView().SetCursor(CursorText).Cursor(); cursor != CursorText {
			t.Fatalf("%T cursor = %v", target, cursor)
		}
	}
}
