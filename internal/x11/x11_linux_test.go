//go:build linux

package x11

import (
	"testing"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func TestKeySymMapping(t *testing.T) {
	tests := []struct {
		sym  uintptr
		code view.KeyCode
		r    rune
	}{
		{0xff51, view.KeyLeft, 0},
		{0xff53, view.KeyRight, 0},
		{0xff0d, view.KeyEnter, 0},
		{0xff1b, view.KeyEscape, 0},
		{0x61, view.KeyA, 'a'},
		{0x63, view.KeyC, 'c'},
	}
	for _, tc := range tests {
		code, r := mapKeySym(tc.sym)
		if code != tc.code || r != tc.r {
			t.Fatalf("mapKeySym(%#x) = %v,%q want %v,%q", tc.sym, code, r, tc.code, tc.r)
		}
	}
}

func TestDecodeFirstRune(t *testing.T) {
	if r, size := decodeFirstRune([]byte("中文")); r != '中' || size != 3 {
		t.Fatalf("decode rune = %q size=%d", r, size)
	}
	if r, size := decodeFirstRune([]byte("ok")); r != 'o' || size != 1 {
		t.Fatalf("decode ascii = %q size=%d", r, size)
	}
}

func TestPrintableText(t *testing.T) {
	if printableText([]byte{'\r'}) {
		t.Fatal("control character was treated as text input")
	}
	if !printableText([]byte("a")) || !printableText([]byte("中")) {
		t.Fatal("printable text was rejected")
	}
}

func TestX11ABILayout(t *testing.T) {
	if got := unsafe.Sizeof(xAnyEvent{}); got != 40 {
		t.Fatalf("XAnyEvent size = %d, want 40", got)
	}
	if got := unsafe.Offsetof(xAnyEvent{}.Window); got != 32 {
		t.Fatalf("XAnyEvent.window offset = %d, want 32", got)
	}
	if got := unsafe.Sizeof(xButtonEvent{}); got != 96 {
		t.Fatalf("XButtonEvent size = %d, want 96", got)
	}
	if got := unsafe.Sizeof(xImage{}); got != 136 {
		t.Fatalf("XImage size = %d, want 136", got)
	}
	if got := unsafe.Offsetof(xImage{}.Data); got != 16 {
		t.Fatalf("XImage.data offset = %d, want 16", got)
	}
}
