//go:build darwin

package cocoa

import (
	"sort"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

type cocoaFontRun struct {
	text   string
	family string
	x      float64
}

// InspectTextFontRuns reads the concrete Core Text fallback faces from a
// shaped attributed line. CTRun string indices map each visual run back to
// the original UTF-16 source without reparsing or reshaping the text.
func (c canvas) InspectTextFontRuns(
	text string,
	paint view.Paint,
) []view.TextFontRun {
	if text == "" || ensureGraphicsRuntime() != nil || loadGlyphRuntime() != nil {
		return nil
	}
	line := createStyledTextLine(text, paint, 0, 0, 0, 255)
	if line == 0 {
		return nil
	}
	defer releaseCFDirect(line)
	runs := glyphRunsDirect(line)
	if runs == 0 || fontAttributeKey == 0 {
		return nil
	}
	source := utf16.Encode([]rune(text))
	resolved := make([]cocoaFontRun, 0, arrayCountDirect(runs))
	for runIndex := int64(0); runIndex < arrayCountDirect(runs); runIndex++ {
		run := arrayValueDirect(runs, runIndex)
		if run == 0 {
			continue
		}
		count := runCountDirect(run)
		if count <= 0 {
			continue
		}
		attributes := runAttributesDirect(run)
		font := dictionaryValueDirect(attributes, fontAttributeKey)
		if font == 0 {
			continue
		}
		family := postScriptName(font)
		if family == "" {
			return nil
		}
		indices := make([]int64, count)
		rng := cfRange{Length: count}
		ctRunGetStringIndices(run, rng, unsafe.Pointer(&indices[0]))
		start, end := indices[0], indices[0]+1
		for _, index := range indices[1:] {
			start = min(start, index)
			end = max(end, index+1)
		}
		if start < 0 || end > int64(len(source)) || start >= end {
			return nil
		}
		runText := string(utf16.Decode(source[start:end]))
		if runText == "" {
			continue
		}
		positions := make([]cgPoint, count)
		runPositionsDirect(run, rng, unsafe.Pointer(&positions[0]))
		x := positions[0].X
		for _, position := range positions[1:] {
			x = min(x, position.X)
		}
		resolved = append(resolved, cocoaFontRun{
			text: runText, family: family, x: x,
		})
	}
	if len(resolved) == 0 {
		return nil
	}
	sort.SliceStable(resolved, func(i, j int) bool {
		return resolved[i].x < resolved[j].x
	})
	result := make([]view.TextFontRun, 0, len(resolved))
	for _, run := range resolved {
		if len(result) > 0 && result[len(result)-1].Family == run.family {
			result[len(result)-1].Text += run.text
			continue
		}
		result = append(result, view.TextFontRun{
			Text: run.text, Family: run.family, Resolved: true,
		})
	}
	return result
}
