package headless

import (
	"image"
	"time"

	"github.com/chuccp/go-view/view"
)

type Session struct {
	backend *Backend
}

func (s *Session) window() *Window {
	if s == nil || s.backend == nil {
		return nil
	}
	s.backend.mu.RLock()
	windows := append([]*Window(nil), s.backend.windows...)
	s.backend.mu.RUnlock()
	for _, window := range windows {
		if window.isActive() {
			return window
		}
	}
	for _, window := range windows {
		if !window.isDestroyed() {
			return window
		}
	}
	return nil
}

// Pump processes one batch of queued wake/paint work.
func (s *Session) Pump() error {
	if s == nil || s.backend == nil {
		return errNilSession
	}
	_, err := s.backend.pumpOnce()
	return err
}

// Settle processes queued work until the virtual windows are idle.
func (s *Session) Settle() error {
	if s == nil || s.backend == nil {
		return errNilSession
	}
	return s.backend.settle()
}

// Wait pumps work for duration, allowing delayed posts and animation frames to
// run, then processes any remaining immediate work.
func (s *Session) Wait(duration time.Duration) error {
	if s == nil || s.backend == nil {
		return errNilSession
	}
	return s.backend.settleFor(duration)
}

// Capture returns the most recently painted frame, scaled to maxDimension.
func (s *Session) Capture(maxDimension int) (*image.RGBA, error) {
	if s == nil || s.backend == nil {
		return nil, errNilSession
	}
	return s.backend.capture(maxDimension)
}

func (s *Session) MouseMove(x, y float32) {
	if w := s.window(); w != nil {
		w.MouseMove(x, y)
	}
}

func (s *Session) MouseLeave() {
	if w := s.window(); w != nil {
		w.MouseLeave()
	}
}

func (s *Session) MouseDown(x, y float32, button view.MouseButton) {
	if w := s.window(); w != nil {
		w.MouseDown(x, y, button)
	}
}

func (s *Session) MouseUp(x, y float32, button view.MouseButton) {
	if w := s.window(); w != nil {
		w.MouseUp(x, y, button)
	}
}

func (s *Session) MouseWheel(x, y, deltaX, deltaY float32) {
	if w := s.window(); w != nil {
		w.MouseWheel(x, y, deltaX, deltaY)
	}
}

func (s *Session) SetSize(width, height int) {
	if w := s.window(); w != nil {
		w.SetSize(width, height)
		w.work(true, true)
	}
}

func (s *Session) TextInput(text string) {
	if w := s.window(); w != nil {
		w.TextInput(text)
	}
}

func (s *Session) Composition(text string, cursor int) {
	if w := s.window(); w != nil {
		w.Composition(text, cursor)
	}
}

func (s *Session) KeyDown(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	if w := s.window(); w != nil {
		w.KeyDown(code, r, shift, ctrl, alt)
	}
}

func (s *Session) KeyUp(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	if w := s.window(); w != nil {
		w.KeyUp(code, r, shift, ctrl, alt)
	}
}

func (s *Session) DragEnter(paths []string, x, y float32) bool {
	if w := s.window(); w != nil {
		return w.DragEnter(paths, x, y)
	}
	return false
}

func (s *Session) DragOver(paths []string, x, y float32) bool {
	if w := s.window(); w != nil {
		return w.DragOver(paths, x, y)
	}
	return false
}

func (s *Session) DragLeave() {
	if w := s.window(); w != nil {
		w.DragLeave()
	}
}

func (s *Session) Drop(paths []string, x, y float32) bool {
	if w := s.window(); w != nil {
		return w.Drop(paths, x, y)
	}
	return false
}

// SetMenu accepts a menu bar configuration without a native display.
