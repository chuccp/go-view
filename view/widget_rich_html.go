package view

import (
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
)

func richTextSpansFromHTML(source string) []RichTextSpan {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	root, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return nil
	}
	spans := make([]RichTextSpan, 0)
	collectRichHTML(root, RichTextStyle{}, &spans)
	return spans
}

func collectRichHTML(n *xhtml.Node, style RichTextStyle, spans *[]RichTextSpan) {
	if n == nil {
		return
	}
	switch n.Type {
	case xhtml.TextNode:
		appendRichText(spans, style, n.Data)
	case xhtml.ElementNode:
		switch n.Data {
		case "script", "style", "head", "title", "meta", "link":
			return
		case "br":
			appendRichText(spans, style, "\n")
			return
		}
		next := richHTMLNodeStyle(n, style)
		block := richHTMLBlock(n.Data)
		if block {
			ensureRichNewline(spans)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collectRichHTML(child, next, spans)
		}
		if block {
			ensureRichNewline(spans)
		}
	case xhtml.DocumentNode:
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collectRichHTML(child, style, spans)
		}
	}
}

func richHTMLNodeStyle(n *xhtml.Node, style RichTextStyle) RichTextStyle {
	switch n.Data {
	case "b", "strong":
		style.Bold = true
	case "i", "em":
		style.Italic = true
	case "u", "ins":
		style.Underline = true
	case "s", "strike", "del":
		style.Strikethrough = true
	case "mark":
		if style.Background.A == 0 {
			style.Background = RGB(255, 255, 0)
		}
	case "font":
		if color, ok := parseRichHTMLColor(richHTMLAttr(n, "color")); ok {
			style.Color = color
		}
	}
	if css := richHTMLAttr(n, "style"); css != "" {
		applyRichHTMLCSS(&style, css)
	}
	return style
}

func applyRichHTMLCSS(style *RichTextStyle, css string) {
	if style == nil {
		return
	}
	for _, decl := range strings.Split(css, ";") {
		key, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "font-weight":
			if strings.EqualFold(value, "bold") || strings.EqualFold(value, "bolder") {
				style.Bold = true
			} else if weight, err := strconv.Atoi(value); err == nil && weight >= 600 {
				style.Bold = true
			}
		case "font-style":
			if strings.EqualFold(value, "italic") || strings.EqualFold(value, "oblique") {
				style.Italic = true
			}
		case "text-decoration", "text-decoration-line":
			lower := strings.ToLower(value)
			if strings.Contains(lower, "underline") {
				style.Underline = true
			}
			if strings.Contains(lower, "line-through") {
				style.Strikethrough = true
			}
		case "color":
			if color, ok := parseRichHTMLColor(value); ok {
				style.Color = color
			}
		case "background", "background-color":
			if color, ok := parseRichHTMLColor(value); ok {
				style.Background = color
			}
		}
	}
}

func parseRichHTMLColor(value string) (Color, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return Color{}, false
	}
	if strings.HasPrefix(value, "#") {
		return parseRichHexColor(value[1:])
	}
	if strings.HasPrefix(value, "rgb(") && strings.HasSuffix(value, ")") {
		return parseRichRGBColor(value[4:len(value)-1], false)
	}
	if strings.HasPrefix(value, "rgba(") && strings.HasSuffix(value, ")") {
		return parseRichRGBColor(value[5:len(value)-1], true)
	}
	switch value {
	case "black":
		return RGB(0, 0, 0), true
	case "white":
		return RGB(255, 255, 255), true
	case "red":
		return RGB(255, 0, 0), true
	case "green":
		return RGB(0, 128, 0), true
	case "lime":
		return RGB(0, 255, 0), true
	case "blue":
		return RGB(0, 0, 255), true
	case "yellow":
		return RGB(255, 255, 0), true
	case "gray", "grey":
		return RGB(128, 128, 128), true
	case "silver":
		return RGB(192, 192, 192), true
	case "maroon":
		return RGB(128, 0, 0), true
	case "navy":
		return RGB(0, 0, 128), true
	case "teal":
		return RGB(0, 128, 128), true
	case "aqua":
		return RGB(0, 255, 255), true
	case "fuchsia":
		return RGB(255, 0, 255), true
	case "orange":
		return RGB(255, 165, 0), true
	case "purple":
		return RGB(128, 0, 128), true
	}
	return Color{}, false
}

func parseRichHexColor(value string) (Color, bool) {
	parse := func(text string) (uint8, bool) {
		n, err := strconv.ParseUint(text, 16, 8)
		return uint8(n), err == nil
	}
	switch len(value) {
	case 3, 4:
		r, okR := parse(strings.Repeat(string(value[0]), 2))
		g, okG := parse(strings.Repeat(string(value[1]), 2))
		b, okB := parse(strings.Repeat(string(value[2]), 2))
		if !okR || !okG || !okB {
			return Color{}, false
		}
		color := Color{R: r, G: g, B: b, A: 255}
		if len(value) == 4 {
			a, ok := parse(strings.Repeat(string(value[3]), 2))
			if !ok {
				return Color{}, false
			}
			color.A = a
		}
		return color, true
	case 6, 8:
		r, okR := parse(value[0:2])
		g, okG := parse(value[2:4])
		b, okB := parse(value[4:6])
		if !okR || !okG || !okB {
			return Color{}, false
		}
		color := Color{R: r, G: g, B: b, A: 255}
		if len(value) == 8 {
			a, ok := parse(value[6:8])
			if !ok {
				return Color{}, false
			}
			color.A = a
		}
		return color, true
	}
	return Color{}, false
}

func parseRichRGBColor(value string, hasAlpha bool) (Color, bool) {
	parts := strings.Split(value, ",")
	if len(parts) != 3 && !(hasAlpha && len(parts) == 4) {
		return Color{}, false
	}
	channel := func(text string) (uint8, bool) {
		text = strings.TrimSpace(text)
		if strings.HasSuffix(text, "%") {
			n, err := strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
			if err != nil {
				return 0, false
			}
			if n < 0 {
				n = 0
			}
			if n > 100 {
				n = 100
			}
			return uint8(n*2.55 + 0.5), true
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 || n > 255 {
			return 0, false
		}
		return uint8(n), true
	}
	r, okR := channel(parts[0])
	g, okG := channel(parts[1])
	b, okB := channel(parts[2])
	if !okR || !okG || !okB {
		return Color{}, false
	}
	color := Color{R: r, G: g, B: b, A: 255}
	if hasAlpha {
		alpha, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
		if err != nil {
			return Color{}, false
		}
		if alpha < 0 {
			alpha = 0
		}
		if alpha > 1 {
			alpha = 1
		}
		color.A = uint8(alpha*255 + 0.5)
	}
	return color, true
}

func richHTMLAttr(n *xhtml.Node, name string) string {
	if n == nil {
		return ""
	}
	for _, attr := range n.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func richHTMLBlock(tag string) bool {
	switch tag {
	case "p", "div", "li", "tr", "blockquote", "pre",
		"h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

func appendRichText(spans *[]RichTextSpan, style RichTextStyle, text string) {
	if spans == nil || text == "" {
		return
	}
	if len(*spans) > 0 && (*spans)[len(*spans)-1].Style == style {
		(*spans)[len(*spans)-1].Text += text
		return
	}
	*spans = append(*spans, RichTextSpan{Text: text, Style: style})
}

func ensureRichNewline(spans *[]RichTextSpan) {
	if spans == nil || len(*spans) == 0 {
		return
	}
	last := (*spans)[len(*spans)-1]
	if strings.HasSuffix(last.Text, "\n") {
		return
	}
	last.Text += "\n"
	(*spans)[len(*spans)-1] = last
}
