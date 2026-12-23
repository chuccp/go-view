package filterpixels

import (
	"image"
	"image/color"
	"math"

	"github.com/chuccp/go-view/view"
)

// Apply runs ordered filters on a straight-alpha RGBA image. bounds is in
// device pixels and limits both sampling and writes.
func Apply(img *image.RGBA, bounds image.Rectangle, filters []view.Filter, scale float32) {
	if img == nil {
		return
	}
	region := bounds.Intersect(img.Bounds())
	for _, filter := range filters {
		filter = filter.Normalize()
		if filter.IsIdentity() {
			continue
		}
		if filter.Blur > 0 {
			blurRGBA(img, region, int(math.Ceil(float64(filter.Blur*scale))))
		}
		applyColorFilter(img, region, filter)
	}
}

func blurRGBA(img *image.RGBA, bounds image.Rectangle, radius int) {
	if radius <= 0 {
		return
	}
	source := img
	target := image.NewRGBA(source.Bounds())
	copy(target.Pix, source.Pix)
	const passes = 3
	for pass := 0; pass < passes; pass++ {
		boxBlurHorizontal(target, source, bounds, radius)
		source, target = target, source
		boxBlurVertical(target, source, bounds, radius)
		source, target = target, source
	}
	copy(img.Pix, source.Pix)
}

func boxBlurHorizontal(target, source *image.RGBA, bounds image.Rectangle, radius int) {
	if bounds.Dx() <= 0 {
		return
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			var red, green, blue, alpha uint64
			count := 0
			for sampleX := max(bounds.Min.X, x-radius); sampleX <= min(bounds.Max.X-1, x+radius); sampleX++ {
				pixel := source.RGBAAt(sampleX, y)
				red += uint64(pixel.R) * uint64(pixel.A)
				green += uint64(pixel.G) * uint64(pixel.A)
				blue += uint64(pixel.B) * uint64(pixel.A)
				alpha += uint64(pixel.A)
				count++
			}
			writePremultiplied(target, x, y, red, green, blue, alpha, count)
		}
	}
}

func boxBlurVertical(target, source *image.RGBA, bounds image.Rectangle, radius int) {
	if bounds.Dy() <= 0 {
		return
	}
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			var red, green, blue, alpha uint64
			count := 0
			for sampleY := max(bounds.Min.Y, y-radius); sampleY <= min(bounds.Max.Y-1, y+radius); sampleY++ {
				pixel := source.RGBAAt(x, sampleY)
				red += uint64(pixel.R) * uint64(pixel.A)
				green += uint64(pixel.G) * uint64(pixel.A)
				blue += uint64(pixel.B) * uint64(pixel.A)
				alpha += uint64(pixel.A)
				count++
			}
			writePremultiplied(target, x, y, red, green, blue, alpha, count)
		}
	}
}

func writePremultiplied(
	target *image.RGBA,
	x, y int,
	red, green, blue, alpha uint64,
	count int,
) {
	outAlpha := uint8(alpha / uint64(count))
	if outAlpha == 0 || alpha == 0 {
		target.SetRGBA(x, y, color.RGBA{})
		return
	}
	target.SetRGBA(x, y, color.RGBA{
		R: uint8(red / alpha),
		G: uint8(green / alpha),
		B: uint8(blue / alpha),
		A: outAlpha,
	})
}

func applyColorFilter(img *image.RGBA, bounds image.Rectangle, filter view.Filter) {
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := img.RGBAAt(x, y)
			if pixel.A == 0 {
				continue
			}
			r, g, b := float64(pixel.R), float64(pixel.G), float64(pixel.B)
			if filter.Brightness != 0 {
				amount := float64(filter.Brightness) * 255
				r, g, b = r+amount, g+amount, b+amount
			}
			if filter.Contrast != 0 {
				factor := 1 + float64(filter.Contrast)
				r = (r-127.5)*factor + 127.5
				g = (g-127.5)*factor + 127.5
				b = (b-127.5)*factor + 127.5
			}
			if filter.Saturation != 0 {
				luma := 0.2126*r + 0.7152*g + 0.0722*b
				factor := 1 + float64(filter.Saturation)
				r = luma + (r-luma)*factor
				g = luma + (g-luma)*factor
				b = luma + (b-luma)*factor
			}
			if filter.Grayscale > 0 {
				amount := math.Min(math.Max(float64(filter.Grayscale), 0), 1)
				luma := 0.2126*r + 0.7152*g + 0.0722*b
				r += (luma - r) * amount
				g += (luma - g) * amount
				b += (luma - b) * amount
			}
			if filter.Sepia > 0 {
				amount := math.Min(math.Max(float64(filter.Sepia), 0), 1)
				sr := 0.393*r + 0.769*g + 0.189*b
				sg := 0.349*r + 0.686*g + 0.168*b
				sb := 0.272*r + 0.534*g + 0.131*b
				r += (sr - r) * amount
				g += (sg - g) * amount
				b += (sb - b) * amount
			}
			if filter.HueRotate != 0 {
				r, g, b = rotateHue(r, g, b, float64(filter.HueRotate))
			}
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Min(math.Max(r+0.5, 0), 255)),
				G: uint8(math.Min(math.Max(g+0.5, 0), 255)),
				B: uint8(math.Min(math.Max(b+0.5, 0), 255)),
				A: pixel.A,
			})
		}
	}
}

func rotateHue(red, green, blue, degrees float64) (float64, float64, float64) {
	angle := degrees * math.Pi / 180
	sin, cos := math.Sin(angle), math.Cos(angle)
	return red*(0.213+cos*0.787-sin*0.213) +
			green*(0.715-cos*0.715-sin*0.715) +
			blue*(0.072-cos*0.072+sin*0.928),
		red*(0.213-cos*0.213+sin*0.143) +
			green*(0.715+cos*0.285+sin*0.140) +
			blue*(0.072-cos*0.072-sin*0.283),
		red*(0.213-cos*0.213-sin*0.787) +
			green*(0.715-cos*0.715+sin*0.715) +
			blue*(0.072+cos*0.928+sin*0.072)
}
