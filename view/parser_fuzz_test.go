package view

import "testing"

func FuzzParseSVGNoPanic(f *testing.F) {
	for _, seed := range []string{
		`<svg viewBox="0 0 24 24"><path d="M0 0H24V24H0Z"/></svg>`,
		`<svg><g><circle cx="12" cy="12" r="8"/></g></svg>`,
		`<svg><path d="M0 0 L NaN 1"/></svg>`,
		`<svg`,
		``,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 32<<10 {
			t.Skip()
		}
		_, _ = ParseSVG(data)
	})
}

func FuzzParseXMLTreeNoPanic(f *testing.F) {
	for _, seed := range []string{
		`<LinearLayout><TextView text="hello"/></LinearLayout>`,
		`<resources><string name="a">A</string></resources>`,
		`<broken`,
		``,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 32<<10 {
			t.Skip()
		}
		_, _ = parseXMLTree(data, "fuzz.xml")
	})
}

func FuzzParseMarkdownNoPanic(f *testing.F) {
	for _, seed := range []string{
		"# title\n\nparagraph",
		"```go\nfmt.Println(\"x\")\n```",
		"- item\n> quote\n***\n",
		"\xff\xfe",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 64<<10 {
			t.Skip()
		}
		first := parseMarkdown(source)
		second := parseMarkdown(source)
		if len(first) != len(second) {
			t.Fatalf("parseMarkdown is not deterministic: %d != %d", len(first), len(second))
		}
	})
}

func FuzzParseUnifiedDiffNoPanic(f *testing.F) {
	for _, seed := range []string{
		"--- a/a.go\n+++ b/a.go\n@@ -1,1 +1,1 @@\n-old\n+new\n",
		"--- /dev/null\n+++ b/new.go\n@@ -0,0 +1,1 @@\n+new\n",
		"@@ malformed @@\n+bad\n",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, diff string) {
		if len(diff) > 64<<10 {
			t.Skip()
		}
		first := ParseUnifiedDiff(diff)
		second := ParseUnifiedDiff(diff)
		if len(first) != len(second) {
			t.Fatalf("ParseUnifiedDiff is not deterministic: %d != %d", len(first), len(second))
		}
	})
}
