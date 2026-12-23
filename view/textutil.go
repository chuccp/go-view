package view

// ellipsizeText shortens text with a trailing ellipsis so it fits maxWidth.
// It returns "" when even the ellipsis does not fit.
func ellipsizeText(c Canvas, text string, p Paint, maxWidth float32) string {
	if c == nil || text == "" || maxWidth <= 0 {
		return ""
	}
	if c.MeasureText(text, p).Width <= maxWidth {
		return text
	}
	const ellipsis = "…"
	ellipsisWidth := c.MeasureText(ellipsis, p).Width
	if ellipsisWidth > maxWidth {
		return ""
	}
	runes := []rune(text)
	low, high := 0, len(runes)
	for low < high {
		mid := (low + high + 1) / 2
		width := c.MeasureText(string(runes[:mid]), p).Width + ellipsisWidth
		if width <= maxWidth {
			low = mid
		} else {
			high = mid - 1
		}
	}
	if low == 0 {
		return ellipsis
	}
	return string(runes[:low]) + ellipsis
}
