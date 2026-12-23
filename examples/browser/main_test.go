package main

import (
	"net/url"
	"strings"
	"testing"
)

func TestBrowserAddress(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{"", ""},
		{"https://example.com/a?b=1", "https://example.com/a?b=1"},
		{"example.com", "https://example.com"},
		{"localhost:8080", "https://localhost:8080"},
		{"hello world", "https://www.google.com/search?q=hello+world"},
	} {
		if got := browserAddress(test.input); got != test.want {
			t.Errorf("browserAddress(%q) = %q, want %q", test.input, got, test.want)
		}
	}
	if got := browserAddress("  "); got != "" {
		t.Errorf("blank address = %q", got)
	}
	if got := browserAddress("https://example.com/?q=" + url.QueryEscape("a b")); !strings.Contains(got, "a+b") {
		t.Errorf("encoded URL = %q", got)
	}
}

func TestTabTitle(t *testing.T) {
	if got := tabTitle("https://example.com/a"); got != "example.com" {
		t.Errorf("tabTitle = %q", got)
	}
	if got := tabTitle(""); got != "New Tab" {
		t.Errorf("empty tabTitle = %q", got)
	}
	if got := truncateTabTitle("abcdefghijklmnopqrstuvwxyz"); len([]rune(got)) != 22 {
		t.Errorf("truncated title length = %d", len([]rune(got)))
	}
}
