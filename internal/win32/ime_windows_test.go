//go:build windows

package win32

import "testing"

func TestUTF16UnitsToRunes(t *testing.T) {
	text := "a你😀"
	cases := map[int]int{0: 0, 1: 1, 2: 2, 3: 3, 4: 3, 5: 3}
	for units, want := range cases {
		if got := utf16UnitsToRunes(text, units); got != want {
			t.Fatalf("utf16UnitsToRunes(%q, %d) = %d, want %d", text, units, got, want)
		}
	}
}
