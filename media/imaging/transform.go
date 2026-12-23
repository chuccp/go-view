// Package imaging provides reusable still-image transforms and contact-sheet
// composition for native media applications.
package imaging

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"

	xdraw "golang.org/x/image/draw"
)

// FitMode controls how a source image is fitted into a destination rectangle.
type FitMode uint8

const (
	// FitCover fills the destination while preserving aspect ratio and crops
	// the overflowing source edges.
	FitCover FitMode = iota
	// FitContain preserves the whole image and adds background bars where the
	// source aspect ratio does not match the destination.
	FitContain
	// FitStretch fills the destination and ignores the source aspect ratio.
	FitStretch
)

// Resize renders src into a new RGBA image. The background is used only by
// FitContain. Nil backgrounds use opaque black.
func Resize(src image.Image, width, height int, fit FitMode, background color.Color) *image.RGBA {
	if src == nil || width <= 0 || height <= 0 {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	fillImage(dst, background)
	Draw(dst, dst.Bounds(), src, fit)
	return dst
}

// Draw renders src into dst using fit and the current destination pixels as
// the background for FitContain.
func Draw(dst draw.Image, target image.Rectangle, src image.Image, fit FitMode) {
	if dst == nil || src == nil || target.Empty() {
		return
	}
	bounds := src.Bounds()
	if bounds.Empty() {
		return
	}
	switch fit {
	case FitStretch:
		xdraw.CatmullRom.Scale(dst, target, src, bounds, xdraw.Src, nil)
	case FitContain:
		scaled := fitRect(bounds.Dx(), bounds.Dy(), target)
		xdraw.CatmullRom.Scale(dst, scaled, src, bounds, xdraw.Src, nil)
	default:
		xdraw.CatmullRom.Scale(dst, target, src, coverSourceRect(bounds, target), xdraw.Src, nil)
	}
}

// SaveJPEG writes an image as JPEG. A quality value <= 0 uses 88.
func SaveJPEG(path string, src image.Image, quality int) error {
	if src == nil {
		return os.ErrInvalid
	}
	if quality <= 0 {
		quality = 88
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return jpeg.Encode(file, src, &jpeg.Options{Quality: quality})
}

func fillImage(dst draw.Image, background color.Color) {
	if dst == nil {
		return
	}
	if background == nil {
		background = color.Black
	}
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: background}, image.Point{}, draw.Src)
}

func fitRect(sourceWidth, sourceHeight int, target image.Rectangle) image.Rectangle {
	if sourceWidth <= 0 || sourceHeight <= 0 || target.Empty() {
		return image.Rectangle{}
	}
	scale := min(
		float64(target.Dx())/float64(sourceWidth),
		float64(target.Dy())/float64(sourceHeight),
	)
	width := max(int(float64(sourceWidth)*scale), 1)
	height := max(int(float64(sourceHeight)*scale), 1)
	left := target.Min.X + (target.Dx()-width)/2
	top := target.Min.Y + (target.Dy()-height)/2
	return image.Rect(left, top, left+width, top+height)
}

func coverSourceRect(bounds image.Rectangle, target image.Rectangle) image.Rectangle {
	sourceAspect := float64(bounds.Dx()) / float64(bounds.Dy())
	targetAspect := float64(target.Dx()) / float64(target.Dy())
	if sourceAspect > targetAspect {
		width := max(int(float64(bounds.Dy())*targetAspect), 1)
		left := bounds.Min.X + (bounds.Dx()-width)/2
		return image.Rect(left, bounds.Min.Y, left+width, bounds.Max.Y)
	}
	height := max(int(float64(bounds.Dx())/targetAspect), 1)
	top := bounds.Min.Y + (bounds.Dy()-height)/2
	return image.Rect(bounds.Min.X, top, bounds.Max.X, top+height)
}
