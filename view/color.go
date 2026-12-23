package view

import (
	"fmt"
	"strings"
)

// Color is a straight-alpha RGBA color.
type Color struct {
	R, G, B, A uint8
}

// Transparent is the zero color.
var Transparent = Color{}

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, A: 255} }

// RGBA returns a color with alpha between 0 and 1.
func RGBA(r, g, b uint8, alpha float32) Color {
	return Color{R: r, G: g, B: b, A: alphaByte(alpha)}
}

// Hex parses "#rgb", "#argb", "#rrggbb" or "#aarrggbb" (Android channel order).
// It panics on invalid input, which is a programming error.
func Hex(s string) Color {
	c, err := parseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func parseHex(s string) (Color, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	var v [8]uint8
	for i := 0; i < len(h) && i < len(v); i++ {
		d, ok := hexDigit(h[i])
		if !ok {
			return Color{}, fmt.Errorf("view: invalid color %q", s)
		}
		v[i] = d
	}
	switch len(h) {
	case 3:
		return Color{R: v[0] * 17, G: v[1] * 17, B: v[2] * 17, A: 255}, nil
	case 4:
		return Color{R: v[1] * 17, G: v[2] * 17, B: v[3] * 17, A: v[0] * 17}, nil
	case 6:
		return Color{R: v[0]<<4 | v[1], G: v[2]<<4 | v[3], B: v[4]<<4 | v[5], A: 255}, nil
	case 8:
		return Color{R: v[2]<<4 | v[3], G: v[4]<<4 | v[5], B: v[6]<<4 | v[7], A: v[0]<<4 | v[1]}, nil
	}
	return Color{}, fmt.Errorf("view: invalid color %q", s)
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func alphaByte(a float32) uint8 {
	if a <= 0 {
		return 0
	}
	if a >= 1 {
		return 255
	}
	return uint8(a*255 + 0.5)
}

// Alpha returns the color with its alpha multiplied by a.
func (c Color) Alpha(a float32) Color {
	c.A = alphaByte(float32(c.A) / 255 * a)
	return c
}

// Mix returns the color t of the way from c to o.
func (c Color) Mix(o Color, t float32) Color {
	if t <= 0 {
		return c
	}
	if t >= 1 {
		return o
	}
	m := func(a, b uint8) uint8 { return uint8(float32(a)*(1-t) + float32(b)*t + 0.5) }
	return Color{R: m(c.R, o.R), G: m(c.G, o.G), B: m(c.B, o.B), A: m(c.A, o.A)}
}
