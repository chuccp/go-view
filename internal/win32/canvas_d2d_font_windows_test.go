//go:build windows && (amd64 || arm64)

package win32

import (
	"reflect"
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestD2DTextFormatUsesConfiguredFontFamilyChain(t *testing.T) {
	yahei := view.NewFontFamilySet("Microsoft YaHei", "Segoe UI")
	paint := view.Paint{
		TextSize: 18, FontFamily: "Microsoft YaHei", FontFamilies: yahei,
	}
	candidates := d2dFontFamilyCandidates(paint)
	want := []string{"Microsoft YaHei", "Segoe UI"}
	if !reflect.DeepEqual(candidates, want) {
		t.Fatalf("D2D font candidates = %#v, want %#v", candidates, want)
	}
	if got := d2dFontFamilyCandidates(view.Paint{TextSize: 18}); !reflect.DeepEqual(got, []string{"Segoe UI"}) {
		t.Fatalf("default D2D font candidate = %#v", got)
	}
	if got := d2dFontFamilyCandidates(view.Paint{TextSize: 18, Monospace: true}); !reflect.DeepEqual(got, []string{"Consolas"}) {
		t.Fatalf("monospace D2D font candidate = %#v", got)
	}

	surface := newD2DTestSurface(t, 100, 60)
	configured := surface.canvas.textFormat(paint)
	if configured == 0 {
		t.Fatal("DirectWrite could not create a text format for Microsoft YaHei")
	}
	if again := surface.canvas.textFormat(paint); again != configured {
		t.Fatal("identical DirectWrite font settings did not reuse the cached text format")
	}
	defaultFormat := surface.canvas.textFormat(view.Paint{TextSize: 18})
	if defaultFormat == 0 {
		t.Fatal("DirectWrite could not create the default text format")
	}
	if configured == defaultFormat {
		t.Fatal("CJK text format still ignores the configured Microsoft YaHei family")
	}
}
