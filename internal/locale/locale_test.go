package locale

import "testing"

func TestCanonical(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"en-us", "en-US"},
		{"ZH-hant-hk", "zh-Hant-HK"},
	}
	for _, tc := range cases {
		if got, err := Canonical(tc.in); err != nil || got != tc.want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, value := range []string{"", "en_US", "zh_CN.UTF-8", "not_a_tag"} {
		if got, err := Canonical(value); err == nil {
			t.Errorf("Canonical(%q) = %q, want error", value, got)
		}
	}
}

func TestNormalizeSystem(t *testing.T) {
	cases := map[string]string{
		"zh_CN.UTF-8":   "zh-CN",
		"en_US@UTF-8":   "en-US",
		"pt-br":         "pt-BR",
		"invalid value": "",
	}
	for input, want := range cases {
		if got := NormalizeSystem(input); got != want {
			t.Errorf("NormalizeSystem(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBaseAndScript(t *testing.T) {
	if got, ok := Base("zh-HK"); !ok || got != "zh" {
		t.Fatalf("Base(zh-HK) = %q, %v", got, ok)
	}
	if got, ok := Script("zh-HK"); !ok || got != "Hant" {
		t.Fatalf("Script(zh-HK) = %q, %v", got, ok)
	}
	if got, ok := Script("zh-CN"); !ok || got != "Hans" {
		t.Fatalf("Script(zh-CN) = %q, %v", got, ok)
	}
}
