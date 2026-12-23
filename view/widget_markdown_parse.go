package view

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

func parseMarkdown(source string) []markdownBlock {
	lines := strings.Split(source, "\n")
	blocks := make([]markdownBlock, 0)
	for i := 0; i < len(lines); {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			i++
			continue
		}
		if marker := strings.TrimSpace(strings.TrimLeft(raw, " ")); strings.HasPrefix(marker, "```") || strings.HasPrefix(marker, "~~~") {
			fence := marker[:3]
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			blocks = append(blocks, markdownBlock{kind: markdownCode, code: code})
			continue
		}
		if level, text, ok := parseMarkdownHeading(trimmed); ok {
			blocks = append(blocks, markdownBlock{kind: markdownHeading, level: level, text: text})
			i++
			continue
		}
		if isMarkdownRule(trimmed) {
			blocks = append(blocks, markdownBlock{kind: markdownRule})
			i++
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			blocks = append(blocks, markdownBlock{
				kind: markdownQuote,
				text: strings.TrimSpace(strings.TrimPrefix(trimmed, ">")),
			})
			i++
			continue
		}
		if ordered, number, text, ok := parseMarkdownListItem(trimmed); ok {
			blocks = append(blocks, markdownBlock{
				kind:    markdownList,
				ordered: ordered,
				number:  number,
				text:    text,
			})
			i++
			continue
		}
		var paragraph []string
		for i < len(lines) {
			current := strings.TrimSpace(lines[i])
			if current == "" || markdownBlockStarts(current) {
				break
			}
			paragraph = append(paragraph, current)
			i++
		}
		if len(paragraph) > 0 {
			blocks = append(blocks, markdownBlock{kind: markdownParagraph, text: strings.Join(paragraph, " ")})
		}
	}
	return blocks
}

func parseMarkdownHeading(line string) (int, string, bool) {
	level := 0
	for level < len(line) && level < 6 && line[level] == '#' {
		level++
	}
	if level == 0 || level >= len(line) || line[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(line[level:]), true
}

func isMarkdownRule(line string) bool {
	if len(line) < 3 {
		return false
	}
	sample := rune(0)
	for _, r := range line {
		if r == ' ' || r == '\t' {
			continue
		}
		if r != '-' && r != '*' && r != '_' {
			return false
		}
		if sample == 0 {
			sample = r
		} else if sample != r {
			return false
		}
	}
	return sample != 0
}

func parseMarkdownListItem(line string) (ordered bool, number int, text string, ok bool) {
	for _, marker := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(line, marker) {
			return false, 0, strings.TrimSpace(line[len(marker):]), true
		}
	}
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 || i+1 >= len(line) || (line[i] != '.' && line[i] != ')') || line[i+1] != ' ' {
		return false, 0, "", false
	}
	number, _ = strconv.Atoi(line[:i])
	return true, number, strings.TrimSpace(line[i+2:]), true
}

func markdownBlockStarts(line string) bool {
	if _, _, ok := parseMarkdownHeading(line); ok {
		return true
	}
	if strings.HasPrefix(line, ">") || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
		return true
	}
	if _, _, _, ok := parseMarkdownListItem(line); ok {
		return true
	}
	return isMarkdownRule(line)
}

func parseMarkdownInline(text string, base markdownTextStyle, link string) []markdownRune {
	var out []markdownRune
	bold, italic, strike, code := false, false, false, false
	appendText := func(value string) {
		style := base
		style.format.Bold = style.format.Bold || bold
		style.format.Italic = style.format.Italic || italic
		style.format.Strikethrough = strike
		style.format.Underline = link != ""
		style.mono = style.mono || code
		style.link = link
		if code {
			style.format.Background = RGBA(127, 127, 127, 0.14)
		}
		if link != "" {
			style.format.Color = Color{}
		}
		for _, r := range value {
			out = append(out, markdownRune{r: r, style: style})
		}
	}
	for i := 0; i < len(text); {
		switch {
		case text[i] == '\\' && i+1 < len(text):
			appendText(string(text[i+1]))
			i += 2
		case strings.HasPrefix(text[i:], "**"):
			bold = !bold
			i += 2
		case strings.HasPrefix(text[i:], "~~"):
			strike = !strike
			i += 2
		case text[i] == '`':
			code = !code
			i++
		case text[i] == '*' || text[i] == '_':
			italic = !italic
			i++
		case text[i] == '[':
			closeLabel := strings.IndexByte(text[i+1:], ']')
			if closeLabel < 0 {
				appendText("[")
				i++
				continue
			}
			closeLabel += i + 1
			if closeLabel+1 >= len(text) || text[closeLabel+1] != '(' {
				appendText("[")
				i++
				continue
			}
			closeURL := strings.IndexByte(text[closeLabel+2:], ')')
			if closeURL < 0 {
				appendText("[")
				i++
				continue
			}
			closeURL += closeLabel + 2
			label := text[i+1 : closeLabel]
			url := strings.TrimSpace(text[closeLabel+2 : closeURL])
			out = append(out, parseMarkdownInline(label, base, url)...)
			i = closeURL + 1
		default:
			r, size := utf8.DecodeRuneInString(text[i:])
			appendText(string(r))
			i += size
		}
	}
	return out
}
