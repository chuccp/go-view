package imaging

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
)

// MapFunc transforms one image into another.
type MapFunc func(image.Image) (image.Image, error)

// Pipeline applies image operations in call order. Every method returns the
// same pipeline so calls can be chained. The first error is retained and
// returned by Build or SaveJPEG; later operations are skipped.
//
//	pipeline := imaging.From(src).
//		Crop(image.Rect(100, 0, 900, 600)).
//		Resize(640, 360, imaging.FitCover, color.Black)
//	err := pipeline.SaveJPEG("preview.jpg", 88)
type Pipeline struct {
	source image.Image
	err    error
}

// From starts an image pipeline.
func From(source image.Image) *Pipeline {
	pipeline := &Pipeline{source: source}
	if source == nil {
		pipeline.err = errors.New("imaging: nil pipeline source")
	}
	return pipeline
}

// Crop keeps the specified rectangle. Coordinates refer to the current image.
func (p *Pipeline) Crop(rectangle image.Rectangle) *Pipeline {
	return p.Map(func(source image.Image) (image.Image, error) {
		clip := rectangle.Intersect(source.Bounds())
		if clip.Empty() {
			return nil, errors.New("imaging: crop rectangle does not overlap the image")
		}
		dst := image.NewRGBA(image.Rect(0, 0, clip.Dx(), clip.Dy()))
		draw.Draw(dst, dst.Bounds(), source, clip.Min, draw.Src)
		return dst, nil
	})
}

// Resize renders the current image into an exact width and height.
func (p *Pipeline) Resize(width, height int, fit FitMode, background color.Color) *Pipeline {
	return p.Map(func(source image.Image) (image.Image, error) {
		if width <= 0 || height <= 0 {
			return nil, errors.New("imaging: resize dimensions must be positive")
		}
		return Resize(source, width, height, fit, background), nil
	})
}

// Contain fits the whole current image into width by height, adding the
// supplied background bars when aspect ratios differ.
func (p *Pipeline) Contain(width, height int, background color.Color) *Pipeline {
	return p.Resize(width, height, FitContain, background)
}

// Cover fills width by height while preserving aspect ratio and cropping
// overflowing source edges.
func (p *Pipeline) Cover(width, height int, background color.Color) *Pipeline {
	return p.Resize(width, height, FitCover, background)
}

// Draw composites another image onto the current image.
func (p *Pipeline) Draw(source image.Image, destination image.Rectangle, fit FitMode) *Pipeline {
	return p.Map(func(current image.Image) (image.Image, error) {
		dst := rgbaCopy(current)
		if dst == nil {
			return nil, errors.New("imaging: invalid draw destination")
		}
		Draw(dst, destination, source, fit)
		return dst, nil
	})
}

// Map applies a custom image transformation. Returning a nil image without
// an error is treated as an invalid transformation.
func (p *Pipeline) Map(transform MapFunc) *Pipeline {
	if p == nil || p.err != nil {
		return p
	}
	if transform == nil {
		p.err = errors.New("imaging: nil image transform")
		return p
	}
	next, err := transform(p.source)
	if err != nil {
		p.err = err
		return p
	}
	if next == nil {
		p.err = errors.New("imaging: image transform returned nil")
		return p
	}
	p.source = next
	return p
}

// Build returns the transformed image and the first pipeline error.
func (p *Pipeline) Build() (image.Image, error) {
	if p == nil {
		return nil, errors.New("imaging: nil pipeline")
	}
	return p.source, p.err
}

// SaveJPEG builds the pipeline and writes its current image as JPEG.
func (p *Pipeline) SaveJPEG(path string, quality int) error {
	source, err := p.Build()
	if err != nil {
		return err
	}
	return SaveJPEG(path, source, quality)
}

func rgbaCopy(source image.Image) *image.RGBA {
	if source == nil {
		return nil
	}
	bounds := source.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(dst, dst.Bounds(), source, bounds.Min, draw.Src)
	return dst
}
