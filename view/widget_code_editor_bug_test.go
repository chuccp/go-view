package view

import (
	"strings"
	"testing"
)

func TestHighlightCodePreservesInvalidUTF8(t *testing.T) {
	source := "func \xff main"
	tokens := HighlightCode(source, "go")
	var rebuilt strings.Builder
	for _, token := range tokens {
		rebuilt.WriteString(token.Text)
	}
	if rebuilt.String() != source {
		t.Fatalf("highlighted source = %q, want %q", rebuilt.String(), source)
	}
}

func TestCodeEditorFallsBackForLossyHighlighter(t *testing.T) {
	editor := NewCodeEditor(&testContext{})
	editor.SetHighlighter(func(string) []CodeToken {
		return []CodeToken{{Text: "wrong", Kind: CodeTokenKeyword}}
	})
	tokens := editor.tokens("func main()")
	if len(tokens) != 1 || tokens[0].Text != "func main()" || tokens[0].Kind != CodeTokenText {
		t.Fatalf("lossy highlighter tokens = %+v", tokens)
	}
}

func FuzzHighlightCodePreservesSource(f *testing.F) {
	for _, seed := range []string{
		"func main() { return 42 }",
		`print("你好\n") # comment`,
		`{"key": "value", "n": -1.25e+3}`,
		"/* open comment",
		"\xff\xfe invalid utf8",
	} {
		f.Add(seed, "go")
		f.Add(seed, "python")
		f.Add(seed, "json")
	}
	f.Fuzz(func(t *testing.T, source, language string) {
		var rebuilt strings.Builder
		for _, token := range HighlightCode(source, language) {
			rebuilt.WriteString(token.Text)
		}
		if rebuilt.String() != source {
			t.Fatalf("highlight lost source: got %q want %q", rebuilt.String(), source)
		}
	})
}
