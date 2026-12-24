package view

import (
	"slices"
	"strings"
)

// TextWrapMode controls how text behaves when a line exceeds available width.
type TextWrapMode uint8

const (
	// TextWrapNone preserves explicit line breaks without automatic wrapping.
	TextWrapNone TextWrapMode = iota
	// TextWrapWords wraps at whitespace and falls back to any rune for an
	// oversized word.
	TextWrapWords
	// TextWrapAnywhere wraps at any rune boundary.
	TextWrapAnywhere
	// TextWrapWholeWords keeps an oversized word intact; normal words still
	// wrap at whitespace.
	TextWrapWholeWords
)

// TextWhitespaceMode controls whitespace before wrapping.
type TextWhitespaceMode uint8

const (
	// TextWhitespacePreserve retains spaces and explicit newlines.
	TextWhitespacePreserve TextWhitespaceMode = iota
	// TextWhitespaceNormal collapses whitespace runs and explicit newlines to
	// single spaces.
	TextWhitespaceNormal
)

// TextOverflowMode controls text that exceeds its visible line budget.
type TextOverflowMode uint8

const (
	TextOverflowClip TextOverflowMode = iota
	TextOverflowEllipsis
)

// TextTransformMode transforms displayed runes without changing GetText or
// copied text.
type TextTransformMode uint8

const (
	TextTransformNone TextTransformMode = iota
	TextTransformUppercase
	TextTransformLowercase
	TextTransformTitle
)

// TextVerticalAlignment controls placement of the complete text block.
type TextVerticalAlignment uint8

const (
	TextVerticalTop TextVerticalAlignment = iota
	TextVerticalCenter
	TextVerticalBottom
)

// TextShadow describes one shadow pass behind displayed text. A non-zero Blur
// is applied by renderers that implement FilterCanvas.
type TextShadow struct {
	OffsetX float32
	OffsetY float32
	Blur    float32
	Color   Color
}

// TextStyle describes formatting for one TextSpan. Zero values inherit the
// TextView style where sensible.
type TextStyle struct {
	FontFamily     string
	FontFallbacks  []string
	FontSize       float32
	FontWeight     int
	Italic         bool
	Underline      bool
	Strikethrough  bool
	Color          Color
	Background     Color
	BaselineOffset float32
}

// TextSpan is a run of text with optional display-only formatting. A nil
// Style inherits the TextView configuration. Span text contributes to GetText
// and copied content; generated ellipses are never inserted into source text.
type TextSpan struct {
	Text  string
	Style *TextStyle
}

func cloneTextSpans(spans []TextSpan) []TextSpan {
	cloned := make([]TextSpan, len(spans))
	for index, span := range spans {
		cloned[index] = TextSpan{Text: span.Text}
		if span.Style != nil {
			style := *span.Style
			style.FontFallbacks = append([]string(nil), span.Style.FontFallbacks...)
			cloned[index].Style = &style
		}
	}
	return cloned
}

// SetItalic controls synthetic or selected italic text and is inherited by
// descendants.
func (v *View) SetItalic(italic bool) *View {
	if v == nil {
		return nil
	}
	v.italic = italic
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetFontWeight selects a numeric weight from 100 to 900. Renderers without
// variable-font support use a regular face below 600 and a bold face at 600
// or above.
func (v *View) SetFontWeight(weight int) *View {
	if v == nil {
		return nil
	}
	if weight <= 0 {
		v.fontWeight = 400
	} else {
		v.fontWeight = min(max(weight, 100), 900)
	}
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetFontFamily selects an inherited platform font family. A comma-separated
// list is interpreted as primary family followed by fallback order. Empty
// restores the renderer default.
func (v *View) SetFontFamily(family string) *View {
	return v.SetFontFamilies(strings.Split(family, ",")...)
}

// SetFontFamilies selects an inherited primary family and ordered fallbacks.
// Empty entries are ignored; no entries restores the renderer default.
func (v *View) SetFontFamilies(families ...string) *View {
	if v == nil {
		return nil
	}
	cleaned := make([]string, 0, len(families))
	for _, family := range families {
		for _, entry := range splitFontFamilies(family) {
			if !slices.Contains(cleaned, entry) {
				cleaned = append(cleaned, entry)
			}
		}
	}
	v.fontFamily = ""
	v.fontFamilies = NewFontFamilySet(cleaned...)
	if len(cleaned) > 0 {
		v.fontFamily = cleaned[0]
	}
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetUnderline controls the inherited text underline decoration.
func (v *View) SetUnderline(enabled bool) *View {
	if v == nil {
		return nil
	}
	v.underline = enabled
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.Invalidate()
	return v
}

// SetStrikeThrough controls the inherited text strike-through decoration.
func (v *View) SetStrikeThrough(enabled bool) *View {
	if v == nil {
		return nil
	}
	v.strikeThrough = enabled
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.Invalidate()
	return v
}

// SetLineHeight sets a fixed line height in DIPs. A non-positive value clears
// the fixed height and restores automatic line spacing.
func (v *View) SetLineHeight(dp float32) *View {
	if v == nil {
		return nil
	}
	v.lineHeight = max(dp, 0)
	if v.lineHeight > 0 {
		v.lineHeightMultiplier = 0
	}
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetLineHeightMultiplier scales the measured font line height. A non-positive
// value restores automatic line spacing.
func (v *View) SetLineHeightMultiplier(multiplier float32) *View {
	if v == nil {
		return nil
	}
	v.lineHeightMultiplier = max(multiplier, 0)
	if v.lineHeightMultiplier > 0 {
		v.lineHeight = 0
	}
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

// SetLetterSpacing adds DIPs between displayed text clusters. Negative values
// may tighten spacing, but renderers must keep glyph order stable.
func (v *View) SetLetterSpacing(dp float32) *View {
	if v == nil {
		return nil
	}
	v.letterSpacing = dp
	v.commitFlags.Or(uint32(commitStyleSubtreeChanged))
	v.RequestLayout()
	return v
}

func (v *View) resolvedItalic() bool {
	return walkAncestors(v, func(n *View) bool { return n.italic })
}

func (v *View) resolvedUnderline() bool {
	return walkAncestors(v, func(n *View) bool { return n.underline })
}

func (v *View) resolvedStrikeThrough() bool {
	return walkAncestors(v, func(n *View) bool { return n.strikeThrough })
}

func (v *View) resolvedFontWeight() int {
	for n := v; n != nil; n = n.parentView() {
		if n.fontWeight > 0 {
			return n.fontWeight
		}
		if n.bold {
			return 700
		}
	}
	return 400
}

func (v *View) resolvedFontFamily() string {
	for n := v; n != nil; n = n.parentView() {
		if n.fontFamily != "" {
			return n.fontFamily
		}
	}
	if families := v.themeFontFamilies(); len(families) > 0 {
		return families[0]
	}
	return ""
}

func (v *View) resolvedFontFallbacks() []string {
	for n := v; n != nil; n = n.parentView() {
		if n.fontFamilies != nil && len(n.fontFamilies.names) > 1 {
			return append([]string(nil), n.fontFamilies.names[1:]...)
		}
	}
	if families := v.themeFontFamilies(); len(families) > 1 {
		return append([]string(nil), families[1:]...)
	}
	return nil
}

func (v *View) resolvedFontFamilyList() []string {
	for n := v; n != nil; n = n.parentView() {
		if n.fontFamilies != nil && len(n.fontFamilies.names) > 0 {
			return append([]string(nil), n.fontFamilies.names...)
		}
		if n.fontFamily != "" {
			return []string{n.fontFamily}
		}
	}
	if families := v.themeFontFamilies(); len(families) > 0 {
		return families
	}
	return nil
}

func (v *View) resolvedFontFamilySet() *FontFamilySet {
	for n := v; n != nil; n = n.parentView() {
		if n.fontFamilies != nil {
			return n.fontFamilies
		}
		if n.fontFamily != "" {
			return NewFontFamilySet(n.fontFamily)
		}
	}
	if families := v.themeFontFamilies(); len(families) > 0 {
		return NewFontFamilySet(families...)
	}
	return nil
}

func (v *View) themeFontFamilies() []string {
	if v == nil {
		return nil
	}
	theme := v.Theme()
	if theme == nil || strings.TrimSpace(theme.FontFamily) == "" {
		return nil
	}
	return splitFontFamilies(theme.FontFamily)
}

func splitFontFamilies(value string) []string {
	parts := strings.Split(value, ",")
	families := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" && !slices.Contains(families, part) {
			families = append(families, part)
		}
	}
	return families
}

func (v *View) localFontFamilyList() []string {
	if v == nil {
		return nil
	}
	if v.fontFamilies != nil {
		return append([]string(nil), v.fontFamilies.names...)
	}
	if v.fontFamily != "" {
		return []string{v.fontFamily}
	}
	return nil
}

func (v *View) resolvedLetterSpacing() float32 {
	for n := v; n != nil; n = n.parentView() {
		if n.letterSpacing != 0 {
			return n.letterSpacing
		}
	}
	return 0
}

func (v *View) resolvedLineHeight() float32 {
	for n := v; n != nil; n = n.parentView() {
		if n.lineHeight > 0 {
			return n.lineHeight
		}
	}
	return 0
}

func (v *View) resolvedLineHeightMultiplier() float32 {
	for n := v; n != nil; n = n.parentView() {
		if n.lineHeightMultiplier > 0 {
			return n.lineHeightMultiplier
		}
	}
	return 0
}
