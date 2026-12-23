package view

import (
	"unicode"

	"golang.org/x/text/unicode/bidi"
)

// TextCluster is one grapheme-like unit in visual left-to-right order. Start
// and End are rune offsets in the original logical text.
type TextCluster struct {
	Text        string
	Start, End  int
	RightToLeft bool
}

// VisualTextClusters resolves paragraph direction and returns grapheme-like
// clusters in visual order. Combining marks stay with their base character.
func VisualTextClusters(text string) []TextCluster {
	logical := splitLogicalClusters(text)
	var paragraph bidi.Paragraph
	if _, err := paragraph.SetString(
		text,
		bidi.DefaultDirection(bidi.LeftToRight),
	); err != nil {
		return logical
	}
	ordering, err := paragraph.Order()
	if err != nil {
		return logical
	}
	result := make([]TextCluster, 0, len(logical))
	for runIndex := 0; runIndex < ordering.NumRuns(); runIndex++ {
		run := ordering.Run(runIndex)
		start, endInclusive := run.Pos()
		end := endInclusive + 1
		var runClusters []TextCluster
		for _, cluster := range logical {
			if cluster.Start < start || cluster.End > end {
				continue
			}
			cluster.RightToLeft = run.Direction() == bidi.RightToLeft
			runClusters = append(runClusters, cluster)
		}
		if run.Direction() == bidi.RightToLeft {
			for left, right := 0, len(runClusters)-1; left < right; left, right = left+1, right-1 {
				runClusters[left], runClusters[right] = runClusters[right], runClusters[left]
			}
		}
		result = append(result, runClusters...)
	}
	if len(result) != len(logical) {
		return logical
	}
	return result
}

func splitLogicalClusters(text string) []TextCluster {
	runes := []rune(text)
	var clusters []TextCluster
	start := 0
	var joinNext bool
	for index, r := range runes {
		continues := index > 0 && (joinNext ||
			unicodeMark(r) || r == '\u200d')
		if continues {
			joinNext = r == '\u200d'
			continue
		}
		if index > 0 {
			clusters = append(clusters, TextCluster{
				Text: string(runes[start:index]), Start: start, End: index,
			})
			start = index
		}
		joinNext = r == '\u200d'
	}
	if start < len(runes) {
		clusters = append(clusters, TextCluster{
			Text: string(runes[start:]), Start: start, End: len(runes),
		})
	}
	return clusters
}

func unicodeMark(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Mc, r)
}
