package view

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

const (
	richTextClipboardMIME = "application/x-goview-rich-text"
	htmlClipboardMIME     = "text/html"
	plainClipboardMIME    = "text/plain"
)

type richTextClipboardPayload struct {
	Spans []RichTextSpan `json:"spans"`
}

// Copy copies the selection as plain text, HTML and the app's rich-text
// payload. It returns false when nothing is selected or the context has no
// clipboard.
func (r *RichTextEditor) Copy() bool {
	if r == nil || r.EditText == nil || r.View == nil {
		return false
	}
	start, end := r.normalizedSelection()
	if start == end {
		return false
	}
	clipboard := r.clipboardAdapter()
	if clipboard == nil {
		return false
	}
	spans := r.selectionSpans(start, end)
	text := string(r.text[start:end])
	payload, err := json.Marshal(richTextClipboardPayload{Spans: spans})
	if err != nil {
		return false
	}
	data := ClipboardData{Items: []ClipboardItem{
		{MIME: richTextClipboardMIME, Data: payload},
		{MIME: htmlClipboardMIME, Data: []byte(richTextHTML(spans))},
		{MIME: plainClipboardMIME, Data: []byte(text)},
	}}
	if err := clipboard.Write(data); err == nil {
		return true
	}
	return clipboard.WriteText(text) == nil
}

// Cut copies the rich selection and removes it.
func (r *RichTextEditor) Cut() bool {
	if !r.Copy() {
		return false
	}
	start, end := r.normalizedSelection()
	if start == end {
		return false
	}
	r.edit(func() { r.EditText.replaceSelection(r.View, nil) })
	return true
}

// Paste inserts rich text when the clipboard carries this app's rich payload;
// otherwise it falls back to plain text.
func (r *RichTextEditor) Paste() bool {
	if r == nil || r.EditText == nil || r.View == nil {
		return false
	}
	clipboard := r.clipboardAdapter()
	if clipboard == nil {
		return false
	}
	data, err := clipboard.Read(richTextClipboardMIME, htmlClipboardMIME, plainClipboardMIME)
	if err == nil {
		if spans, ok := richTextSpansFromClipboard(data); ok {
			return r.insertRichSpans(spans)
		}
		for _, item := range data.Items {
			if item.MIME != htmlClipboardMIME {
				continue
			}
			if spans := richTextSpansFromHTML(string(item.Data)); len(spans) > 0 {
				return r.insertRichSpans(spans)
			}
		}
		if text := clipboardText(data); text != "" {
			return r.insertRichSpans([]RichTextSpan{{Text: text, Style: r.active}})
		}
	}
	text, err := clipboard.ReadText()
	if err != nil {
		return false
	}
	text = r.cleanInput(text)
	if text == "" {
		return false
	}
	return r.insertRichSpans([]RichTextSpan{{Text: text, Style: r.active}})
}

func (r *RichTextEditor) selectionSpans(start, end int) []RichTextSpan {
	start = clampInt(start, 0, len(r.text))
	end = clampInt(end, 0, len(r.text))
	if start >= end {
		return nil
	}
	r.normalizeStyles()
	spans := make([]RichTextSpan, 0)
	current := r.styles[start]
	var runes []rune
	flush := func() {
		if len(runes) == 0 {
			return
		}
		spans = append(spans, RichTextSpan{Text: string(runes), Style: current})
		runes = runes[:0]
	}
	for i := start; i < end; i++ {
		if r.styles[i] != current {
			flush()
			current = r.styles[i]
		}
		runes = append(runes, r.text[i])
	}
	flush()
	return spans
}

func (r *RichTextEditor) insertRichSpans(spans []RichTextSpan) bool {
	var text []rune
	var styles []RichTextStyle
	for _, span := range spans {
		cleaned := r.cleanInput(span.Text)
		if cleaned == "" {
			continue
		}
		for _, rr := range cleaned {
			text = append(text, rr)
			styles = append(styles, span.Style)
		}
	}
	if len(text) == 0 {
		return false
	}
	start, _ := r.normalizedSelection()
	r.edit(func() { r.EditText.replaceSelection(r.View, text) })
	end := start + len(text)
	r.normalizeStyles()
	if end <= len(r.styles) {
		copy(r.styles[start:end], styles)
	}
	r.selStart, r.selEnd = end, end
	r.normalizeStyles()
	r.Invalidate()
	return true
}

func richTextSpansFromClipboard(data ClipboardData) ([]RichTextSpan, bool) {
	for _, item := range data.Items {
		if item.MIME != richTextClipboardMIME {
			continue
		}
		var payload richTextClipboardPayload
		if err := json.Unmarshal(item.Data, &payload); err != nil {
			continue
		}
		if len(payload.Spans) > 0 {
			return payload.Spans, true
		}
	}
	return nil, false
}

func clipboardText(data ClipboardData) string {
	for _, item := range data.Items {
		if item.MIME == plainClipboardMIME {
			return string(item.Data)
		}
	}
	return ""
}

func richTextHTML(spans []RichTextSpan) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html><body>")
	for _, span := range spans {
		writeRichTextSpanHTML(&b, span)
	}
	b.WriteString("</body></html>")
	return b.String()
}

func writeRichTextSpanHTML(b *strings.Builder, span RichTextSpan) {
	if b == nil {
		return
	}
	var tags []string
	if span.Style.Bold {
		tags = append(tags, "b")
		b.WriteString("<b>")
	}
	if span.Style.Italic {
		tags = append(tags, "i")
		b.WriteString("<i>")
	}
	if span.Style.Underline {
		tags = append(tags, "u")
		b.WriteString("<u>")
	}
	if span.Style.Strikethrough {
		tags = append(tags, "s")
		b.WriteString("<s>")
	}
	if style := richTextCSS(span.Style); style != "" {
		tags = append(tags, "span")
		b.WriteString(`<span style="`)
		b.WriteString(style)
		b.WriteString(`">`)
	}
	text := html.EscapeString(span.Text)
	text = strings.ReplaceAll(text, "\n", "<br>")
	b.WriteString(text)
	for i := len(tags) - 1; i >= 0; i-- {
		b.WriteString("</")
		b.WriteString(tags[i])
		b.WriteString(">")
	}
}

func richTextCSS(style RichTextStyle) string {
	var values []string
	if color := richTextColorCSS("color", style.Color); color != "" {
		values = append(values, color)
	}
	if color := richTextColorCSS("background-color", style.Background); color != "" {
		values = append(values, color)
	}
	return strings.Join(values, ";")
}

func richTextColorCSS(property string, color Color) string {
	if color.A == 0 {
		return ""
	}
	if color.A == 255 {
		return fmt.Sprintf("%s:#%02x%02x%02x", property, color.R, color.G, color.B)
	}
	return fmt.Sprintf("%s:rgba(%d,%d,%d,%.3f)",
		property, color.R, color.G, color.B, float64(color.A)/255)
}
