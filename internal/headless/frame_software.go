//go:build !darwin

package headless

import (
	"errors"

	"github.com/chuccp/go-view/internal/softcanvas"
)

func newFrameCanvas(width, height int, density float32, fallbackFonts []string) (frameCanvas, error) {
	canvas := softcanvas.NewWithOptions(width, height, density, fallbackFonts)
	if canvas == nil {
		return nil, errors.New("goview: invalid headless canvas size")
	}
	return canvas, nil
}
