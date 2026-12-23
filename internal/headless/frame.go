package headless

import (
	"image"

	"github.com/chuccp/go-view/view"
)

type frameCanvas interface {
	view.Canvas
	Snapshot() *image.RGBA
	Close()
}
