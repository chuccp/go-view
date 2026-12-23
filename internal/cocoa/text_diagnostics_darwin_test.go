//go:build darwin

package cocoa

import (
	"strings"
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestCoreTextFontDiagnosticsFollowFallbackRuns(t *testing.T) {
	var canvas canvas
	paint := view.Paint{
		TextSize:     18,
		FontFamilies: view.NewFontFamilySet("Menlo"),
	}
	runs := canvas.InspectTextFontRuns("A中文", paint)
	if len(runs) < 2 {
		t.Fatalf("mixed Core Text font runs = %+v", runs)
	}
	var text strings.Builder
	for _, run := range runs {
		if run.Text == "" || run.Family == "" || !run.Resolved {
			t.Fatalf("unresolved Core Text font run = %+v", run)
		}
		text.WriteString(run.Text)
	}
	if text.String() != "A中文" {
		t.Fatalf("diagnostic source coverage = %q", text.String())
	}
	if runs[0].Family == runs[len(runs)-1].Family {
		t.Fatalf("Menlo and CJK fallback reported the same face: %+v", runs)
	}
}
