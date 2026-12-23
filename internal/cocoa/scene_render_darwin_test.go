//go:build darwin

package cocoa

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestSceneMeasureCanvas(t *testing.T) {
	canvas := newSceneMeasureCanvas(2, true)
	if canvas == nil || canvas.measure == nil {
		t.Fatal("scene measure canvas was not created")
	}
	defer canvas.dispose()
	if !canvas.SupportsPartialPaint() {
		t.Fatal("opaque scene measure canvas should allow partial scene recording")
	}
	if size := canvas.MeasureText("scene", view.Paint{TextSize: 14}); size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("MeasureText = %+v", size)
	}
	canvas.partial = false
	if canvas.SupportsPartialPaint() {
		t.Fatal("transparent scene measure canvas must record a complete frame")
	}
}
