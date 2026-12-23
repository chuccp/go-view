package headless

import (
	"errors"
	"image"

	xdraw "golang.org/x/image/draw"
)

type CaptureOptions struct {
	MaxDimension int
}

// Capture returns the most recently painted root frame, scaled so its longest
// edge is at most MaxDimension.
func (b *Backend) Capture(options CaptureOptions) (*image.RGBA, error) {
	if b == nil {
		return nil, errNilBackend
	}
	return b.capture(options.MaxDimension)
}

func (b *Backend) capture(maxDimension int) (*image.RGBA, error) {
	b.mu.RLock()
	windows := append([]*Window(nil), b.windows...)
	b.mu.RUnlock()
	var frame *image.RGBA
	for _, window := range windows {
		if window.isActive() {
			frame = window.frameImage()
			break
		}
	}
	if frame == nil {
		for _, window := range windows {
			if frame = window.frameImage(); frame != nil {
				break
			}
		}
	}
	if frame == nil {
		return nil, errors.New("goview: no headless frame has been painted")
	}
	if maxDimension <= 0 {
		maxDimension = maxScreenshotDimension
	}
	bounds := frame.Bounds()
	if max(bounds.Dx(), bounds.Dy()) > maxDimension {
		width := bounds.Dx()
		height := bounds.Dy()
		if width >= height {
			height = max(1, height*maxDimension/width)
			width = maxDimension
		} else {
			width = max(1, width*maxDimension/height)
			height = maxDimension
		}
		scaled := image.NewRGBA(image.Rect(0, 0, width, height))
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), frame, frame.Bounds(), xdraw.Src, nil)
		frame = scaled
	}
	return frame, nil
}
