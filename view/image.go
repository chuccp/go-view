package view

// Image is an RGBA bitmap. Pix is row-major, four bytes per pixel in R, G, B,
// A order, and must hold at least Width*Height*4 bytes.
//
// Images are immutable by convention; create a new Image to change pixels
// after it has been used by a view.
type Image struct {
	Width    int
	Height   int
	Pix      []byte
	revision uint64
}

// NewImage allocates a transparent RGBA image.
func NewImage(width, height int) *Image {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	size, ok := imageByteLen(width, height)
	if !ok {
		return &Image{}
	}
	return &Image{Width: width, Height: height, Pix: make([]byte, size), revision: 1}
}

// NewImageFromRGBATakeOwnership wraps pixel data without copying it. The caller
// must not modify pix after this call. Invalid dimensions or a short/padded
// buffer return nil.
func NewImageFromRGBATakeOwnership(width, height int, pix []byte) *Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	size, ok := imageByteLen(width, height)
	if !ok || len(pix) < size {
		return nil
	}
	return &Image{Width: width, Height: height, Pix: pix[:size], revision: 1}
}

// NewImageFromRGBA wraps pixel data. It copies pix so later changes to the
// caller's slice do not affect the image. Invalid dimensions or a short/padded
// buffer return nil.
func NewImageFromRGBA(width, height int, pix []byte) *Image {
	if width <= 0 || height <= 0 {
		return nil
	}
	size, ok := imageByteLen(width, height)
	if !ok {
		return nil
	}
	if len(pix) < size {
		return nil
	}
	return &Image{
		Width: width, Height: height, Pix: append([]byte(nil), pix[:size]...),
		revision: 1,
	}
}

func imageByteLen(width, height int) (int, bool) {
	if width <= 0 || height <= 0 {
		return 0, true
	}
	maximumInt := int(^uint(0) >> 1)
	if width > maximumInt/4 {
		return 0, false
	}
	rowBytes := width * 4
	if height > maximumInt/rowBytes {
		return 0, false
	}
	return rowBytes * height, true
}

// Bounds returns the image width and height in pixels.
func (img *Image) Bounds() (width, height int) {
	if img == nil {
		return 0, 0
	}
	return img.Width, img.Height
}

// At returns the pixel at x,y. Out-of-range coordinates return Transparent.
func (img *Image) At(x, y int) Color {
	if img == nil || x < 0 || y < 0 || x >= img.Width || y >= img.Height {
		return Transparent
	}
	i := (y*img.Width + x) * 4
	if i < 0 || i+3 >= len(img.Pix) {
		return Transparent
	}
	return Color{R: img.Pix[i], G: img.Pix[i+1], B: img.Pix[i+2], A: img.Pix[i+3]}
}

// Set stores a pixel at x,y. Out-of-range coordinates are ignored.
func (img *Image) Set(x, y int, c Color) {
	if img == nil || x < 0 || y < 0 || x >= img.Width || y >= img.Height {
		return
	}
	i := (y*img.Width + x) * 4
	if i < 0 || i+3 >= len(img.Pix) {
		return
	}
	if img.Pix[i] == c.R && img.Pix[i+1] == c.G &&
		img.Pix[i+2] == c.B && img.Pix[i+3] == c.A {
		return
	}
	img.Pix[i] = c.R
	img.Pix[i+1] = c.G
	img.Pix[i+2] = c.B
	img.Pix[i+3] = c.A
	img.revision++
}

// Revision identifies immutable image content for renderer resource caches.
func (img *Image) Revision() uint64 {
	if img == nil {
		return 0
	}
	return img.revision
}
