//go:build darwin

package headless

import "github.com/chuccp/go-view/internal/cocoa"

func newFrameCanvas(width, height int, density float32, _ []string) (frameCanvas, error) {
	return cocoa.NewOffscreenFrameScale(width, height, float64(density))
}
