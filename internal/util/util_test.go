package util

import (
	"path/filepath"
	"testing"
)

func TestStrings(t *testing.T) {
	if !IsBlank(" \t\r\n") || IsBlank("x") {
		t.Fatal("IsBlank returned the wrong result")
	}
	if IsNotBlank(" \t") || !IsNotBlank("x") {
		t.Fatal("IsNotBlank returned the wrong result")
	}
	if !Contains([]string{"a", "b"}, "b") || Contains([]string{"a", "b"}, "c") {
		t.Fatal("Contains returned the wrong result")
	}
	if !HasControl("a\x00b") || HasControl("plain tab") {
		t.Fatal("HasControl returned the wrong result")
	}
}

func TestNumeric(t *testing.T) {
	if got := ClampInt(12, 0, 10); got != 10 {
		t.Fatalf("ClampInt = %d", got)
	}
	if got := ClampFloat(-2, 0, 1); got != 0 {
		t.Fatalf("ClampFloat = %v", got)
	}
	if got := Clamp01(0.25); got != 0.25 {
		t.Fatalf("Clamp01 = %v", got)
	}
	if got := Abs(-1.5); got != 1.5 {
		t.Fatalf("Abs = %v", got)
	}
}

func TestCleanAbsolutePath(t *testing.T) {
	base := t.TempDir()
	path, err := CleanAbsolutePath(" " + filepath.Join(base, "nested", "..", "file") + " ")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "file"); path != want {
		t.Fatalf("clean path = %q, want %q", path, want)
	}
	for _, value := range []string{"", " \t", "relative", "bad\x01path"} {
		if _, err := CleanAbsolutePath(value); err == nil {
			t.Fatalf("CleanAbsolutePath(%q) accepted an invalid path", value)
		}
	}
}
