package i18n

import "testing"

func FuzzFormatMessageNeverPanics(f *testing.F) {
	for _, seed := range []string{
		"hello",
		"hello {name}",
		"{count, plural, =0 {none} one {one} other {# items}}",
		"{choice, select, a {A} other {fallback}}",
		"{unclosed",
		"{{{{{{",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, template string) {
		args := map[string]any{
			"name":   "Ada",
			"count":  2,
			"choice": "a",
		}
		first := formatMessage(template, args)
		second := formatMessage(template, args)
		if first != second {
			t.Fatalf("formatMessage is not deterministic: %q != %q", first, second)
		}
	})
}

func FuzzDecodeCatalogNeverPanics(f *testing.F) {
	for _, seed := range []string{
		`{}`,
		`{"@@locale":"en","hello":"world"}`,
		`{"hello":42}`,
		`not json`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = decodeCatalog(data)
	})
}
