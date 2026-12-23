package headless

import (
	"testing"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type recordingHost struct {
	paints int
}

func (h *recordingHost) Resize(float32, float32, float32)              {}
func (h *recordingHost) Visible(bool)                                  {}
func (h *recordingHost) Activate(bool)                                 {}
func (h *recordingHost) SystemThemeChanged(bool)                       {}
func (h *recordingHost) Paint(view.Canvas)                             { h.paints++ }
func (h *recordingHost) MouseMove(float32, float32)                    {}
func (h *recordingHost) MouseLeave()                                   {}
func (h *recordingHost) MouseDown(float32, float32, view.MouseButton)  {}
func (h *recordingHost) MouseUp(float32, float32, view.MouseButton)    {}
func (h *recordingHost) MouseWheel(float32, float32, float32, float32) {}
func (h *recordingHost) TextInput(rune)                                {}
func (h *recordingHost) TextInputString(string)                        {}
func (h *recordingHost) Composition(string, int)                       {}
func (h *recordingHost) KeyDown(view.KeyCode, rune, bool, bool, bool)  {}
func (h *recordingHost) KeyUp(view.KeyCode, rune, bool, bool, bool)    {}
func (h *recordingHost) CloseRequested() bool                          { return true }
func (h *recordingHost) NativeDestroyed()                              {}
func (h *recordingHost) ReportPanic(any)                               {}

func TestRunPumpsQueuedWakeAndPaint(t *testing.T) {
	backend, err := New()
	if err != nil {
		t.Fatal(err)
	}
	b := backend.(*Backend)
	host := &recordingHost{}
	windowValue, err := b.CreateWindow(host, system.Options{Width: 320, Height: 200})
	if err != nil {
		t.Fatal(err)
	}
	window := windowValue.(*Window)
	window.Show()
	window.Wake()

	if err := b.Run(); err != nil {
		t.Fatal(err)
	}
	if host.paints != 1 {
		t.Fatalf("Paint calls = %d, want 1", host.paints)
	}
}
