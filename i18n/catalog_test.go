package i18n

import (
	"testing"
	"testing/fstest"
)

const zhCatalog = `{
  "@@locale": "zh-Hans",
  "hello": "你好 {name}",
  "saved": "{count} 个已保存连接",
  "onlyZh": "只有中文",
  "page": "{total, plural, =0 {没有行} other {# 行}} · 第 {page} / {pages} 页",
  "@saved": {"placeholders": {"count": {"type": "int"}}}
}`

const enCatalog = `{
  "@@locale": "en",
  "hello": "Hello {name}",
  "saved": "{count, plural, =0 {No saved connections} one {# saved connection} other {# saved connections}}",
  "page": "{total, plural, =0 {No rows} one {# row} other {# rows}} · Page {page} of {pages}",
  "onlyEnglish": "English only"
}`

func newTestCatalog(t *testing.T) *Catalog {
	t.Helper()
	catalog, err := NewCatalog(fstest.MapFS{
		"zh-Hans.json": {Data: []byte(zhCatalog)},
		"en.json":      {Data: []byte(enCatalog)},
	}, "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestCatalogFallbackAndPlural(t *testing.T) {
	catalog := newTestCatalog(t)
	if got := catalog.Languages(); len(got) != 2 || got[0] != "zh-Hans" || got[1] != "en" {
		t.Fatalf("languages = %v", got)
	}
	if got := catalog.LocaleFor("en-US"); got != "en" {
		t.Fatalf("en-US -> %q", got)
	}
	if got := catalog.LocaleFor("zh-CN"); got != "zh-Hans" {
		t.Fatalf("zh-CN -> %q", got)
	}
	if got := catalog.LocaleFor("fr-CA"); got != "zh-Hans" {
		t.Fatalf("fr-CA -> %q", got)
	}
	if got := catalog.Format("zh-CN", "hello", map[string]any{"name": "小明"}); got != "你好 小明" {
		t.Fatalf("hello = %q", got)
	}
	if got := catalog.Format("en", "saved", map[string]any{"count": 0}); got != "No saved connections" {
		t.Fatalf("count 0 = %q", got)
	}
	if got := catalog.Format("en", "saved", map[string]any{"count": 1}); got != "1 saved connection" {
		t.Fatalf("count 1 = %q", got)
	}
	if got := catalog.Format("en", "saved", map[string]any{"count": 3}); got != "3 saved connections" {
		t.Fatalf("count 3 = %q", got)
	}
	if got := catalog.Format("en", "page", map[string]any{"total": 2, "page": 1, "pages": 3}); got != "2 rows · Page 1 of 3" {
		t.Fatalf("page = %q", got)
	}
	if got := catalog.Format("en", "onlyZh", nil); got != "只有中文" {
		t.Fatalf("source fallback = %q", got)
	}
	if got := catalog.Format("zh-Hans", "onlyEnglish", nil); got != "onlyEnglish" {
		t.Fatalf("missing key = %q", got)
	}
	if got := catalog.Format("en", "missing", nil); got != "missing" {
		t.Fatalf("missing = %q", got)
	}
}

func TestFormatMessageHonorsEmptyICUChoices(t *testing.T) {
	cases := []struct {
		template string
		args     map[string]any
	}{
		{`{choice, select, empty {} other {fallback}}`, map[string]any{"choice": "empty"}},
		{`{count, plural, =0 {} other {fallback}}`, map[string]any{"count": 0}},
		{`{count, plural, one {} other {fallback}}`, map[string]any{"count": 1}},
	}
	for _, tc := range cases {
		if got := formatMessage(tc.template, tc.args); got != "" {
			t.Errorf("formatMessage(%q, %v) = %q, want empty choice", tc.template, tc.args, got)
		}
	}
}

func TestCatalogLocaleMatchingUsesBCP47(t *testing.T) {
	catalog, err := NewCatalog(fstest.MapFS{
		"zh-Hans.json": {Data: []byte(`{"@@locale":"zh-Hans","name":"简体"}`)},
		"zh-Hant.json": {Data: []byte(`{"@@locale":"zh-Hant","name":"繁體"}`)},
		"en.json":      {Data: []byte(`{"@@locale":"en","name":"English"}`)},
		"pt-BR.json":   {Data: []byte(`{"@@locale":"pt-BR","name":"Português do Brasil"}`)},
		"es-419.json":  {Data: []byte(`{"@@locale":"es-419","name":"Español latinoamericano"}`)},
	}, "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		tag  string
		want string
	}{
		{"zh-CN", "zh-Hans"},
		{"zh-TW", "zh-Hant"},
		{"zh-HK", "zh-Hant"},
		{"zh-MO", "zh-Hant"},
		{"en-GB", "en"},
		{"pt-PT", "pt-BR"},
		{"es-MX", "es-419"},
		{"en_US", "zh-Hans"},
		{"not_a_tag", "zh-Hans"},
		{"fr-CA", "zh-Hans"},
	}
	for _, tc := range cases {
		if got := catalog.LocaleFor(tc.tag); got != tc.want {
			t.Errorf("LocaleFor(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}
}

func TestNewCatalogRejectsInvalidLanguageTags(t *testing.T) {
	if _, err := NewCatalog(fstest.MapFS{
		"en.json": {Data: []byte(enCatalog)},
	}, "en_US"); err == nil {
		t.Fatal("expected invalid source language error")
	}
	if _, err := NewCatalog(fstest.MapFS{
		"en.json":  {Data: []byte(`{"@@locale":"en","name":"English"}`)},
		"bad.json": {Data: []byte(`{"@@locale":"en_US","name":"Bad"}`)},
	}, "en"); err == nil {
		t.Fatal("expected invalid catalog language error")
	}
	if _, err := NewCatalog(fstest.MapFS{
		"one.json": {Data: []byte(`{"@@locale":"EN-us","name":"One"}`)},
		"two.json": {Data: []byte(`{"@@locale":"en-US","name":"Two"}`)},
	}, "en-US"); err == nil {
		t.Fatal("expected duplicate canonical language error")
	}
}

func TestCatalogStoresCanonicalLanguageTags(t *testing.T) {
	catalog, err := NewCatalog(fstest.MapFS{
		"en.json": {Data: []byte(`{"@@locale":"EN-us","name":"English"}`)},
	}, "en-us")
	if err != nil {
		t.Fatal(err)
	}
	if got := catalog.Source(); got != "en-US" {
		t.Fatalf("source = %q, want en-US", got)
	}
	if got := catalog.Languages(); len(got) != 1 || got[0] != "en-US" {
		t.Fatalf("languages = %v, want [en-US]", got)
	}
	if got := catalog.LocaleFor("EN-us"); got != "en-US" {
		t.Fatalf("LocaleFor = %q, want en-US", got)
	}
}

func TestGlobalCatalogLocaleAndListeners(t *testing.T) {
	catalog := newTestCatalog(t)
	Register(catalog)
	t.Cleanup(func() {
		Register(nil)
		global.mu.Lock()
		global.chosen = ""
		global.listeners = nil
		global.mu.Unlock()
	})

	var changes []string
	cancel := OnLocaleChanged(func(locale string) { changes = append(changes, locale) })
	SetLocale("en")
	if Locale() != "en" {
		t.Fatalf("locale = %q", Locale())
	}
	if ChosenLocale() != "en" {
		t.Fatalf("chosen = %q", ChosenLocale())
	}
	if got := T("hello", "name", "Ada"); got != "Hello Ada" {
		t.Fatalf("T = %q", got)
	}
	if got := Format("en", "saved", map[string]any{"count": 2}); got != "2 saved connections" {
		t.Fatalf("Format = %q", got)
	}
	if len(changes) != 1 || changes[0] != "en" {
		t.Fatalf("changes = %v", changes)
	}
	SetLocale("zh_CN")
	if got := ChosenLocale(); got != "en" {
		t.Fatalf("invalid locale changed choice to %q", got)
	}
	if len(changes) != 1 {
		t.Fatalf("invalid locale notified listeners: %v", changes)
	}
	cancel()
	SetLocale("zh-Hans")
	if len(changes) != 1 {
		t.Fatalf("cancelled listener ran: %v", changes)
	}
	if got := T("hello", "name", "小明"); got != "你好 小明" {
		t.Fatalf("T zh = %q", got)
	}
}

func TestNewCatalogRequiresSource(t *testing.T) {
	if _, err := NewCatalog(fstest.MapFS{
		"en.json": {Data: []byte(enCatalog)},
	}, "zh-Hans"); err == nil {
		t.Fatal("expected a missing source error")
	}
}

func TestAutonym(t *testing.T) {
	cases := map[string]string{
		"zh-Hans": "简体中文",
		"zh-HK":   "繁體中文",
		"en-US":   "English",
		"ja-JP":   "日本語",
		"en_US":   "en_US",
	}
	for tag, want := range cases {
		if got := Autonym(tag); got != want {
			t.Errorf("Autonym(%q) = %q, want %q", tag, got, want)
		}
	}
}
