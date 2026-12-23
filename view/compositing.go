package view

import (
	"fmt"
	"math"
	"strings"
)

// BlendMode selects how an isolated View layer is composited onto its parent.
type BlendMode uint8

const (
	BlendNormal BlendMode = iota
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendSoftLight
	BlendHardLight
	BlendDarken
	BlendLighten
	BlendDifference
	BlendExclusion
)

// String returns the canonical XML and animator name for a blend mode.
func (m BlendMode) String() string {
	switch m {
	case BlendMultiply:
		return "multiply"
	case BlendScreen:
		return "screen"
	case BlendOverlay:
		return "overlay"
	case BlendSoftLight:
		return "softLight"
	case BlendHardLight:
		return "hardLight"
	case BlendDarken:
		return "darken"
	case BlendLighten:
		return "lighten"
	case BlendDifference:
		return "difference"
	case BlendExclusion:
		return "exclusion"
	default:
		return "normal"
	}
}

// ParseBlendMode parses a blend mode name. Unknown names return an error so
// configuration does not silently degrade.
func ParseBlendMode(value string) (BlendMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "normal", "src_over", "sourceover":
		return BlendNormal, nil
	case "multiply":
		return BlendMultiply, nil
	case "screen":
		return BlendScreen, nil
	case "overlay":
		return BlendOverlay, nil
	case "softlight", "soft_light":
		return BlendSoftLight, nil
	case "hardlight", "hard_light":
		return BlendHardLight, nil
	case "darken":
		return BlendDarken, nil
	case "lighten":
		return BlendLighten, nil
	case "difference":
		return BlendDifference, nil
	case "exclusion":
		return BlendExclusion, nil
	default:
		return BlendNormal, fmt.Errorf("view: unsupported blend mode %q", value)
	}
}

// ViewMask limits the alpha of an isolated View layer. Path is evaluated in
// the View's local DIP rectangle; Luminance maps its image over the same box,
// using luminance multiplied by source alpha as mask coverage.
type ViewMask struct {
	Path      *Path
	Luminance *Image
	Invert    bool
	// Opacity scales coverage. Zero means opaque coverage (1).
	Opacity float32
}

// Clone returns a detached copy of the mask description.
func (m *ViewMask) Clone() *ViewMask {
	if m == nil {
		return nil
	}
	out := *m
	if m.Path != nil {
		out.Path = m.Path.Clone()
	}
	return &out
}

// MaskCoverage returns mask coverage in [0,1] at local coordinates x,y inside
// a View box of width x height DIP.
func MaskCoverage(mask *ViewMask, width, height, x, y float32) float32 {
	if mask == nil {
		return 1
	}
	coverage := float32(1)
	hasPath := mask.Path != nil
	hasImage := mask.Luminance != nil
	if hasPath {
		if mask.Path.ContainsPoint(x, y) {
			coverage = 1
		} else {
			coverage = 0
		}
	}
	if hasImage && width > 0 && height > 0 {
		u := x / width
		v := y / height
		var lum float32
		img := mask.Luminance
		if u >= 0 && u <= 1 && v >= 0 && v <= 1 && img.Width > 0 && img.Height > 0 && len(img.Pix) >= img.Width*img.Height*4 {
			px := int(u * float32(img.Width))
			py := int(v * float32(img.Height))
			if px >= img.Width {
				px = img.Width - 1
			}
			if py >= img.Height {
				py = img.Height - 1
			}
			off := (py*img.Width + px) * 4
			r, g, b, a := float32(img.Pix[off]), float32(img.Pix[off+1]), float32(img.Pix[off+2]), float32(img.Pix[off+3])
			l := (0.299*r + 0.587*g + 0.114*b) / 255
			la := a / 255
			// Treat bitmap pixels as straight RGBA; transparent pixels mask out.
			lum = l * la
		}
		// Combine multiple mask sources by minimum so both constraints apply.
		coverage = min(coverage, lum)
	}
	if mask.Invert {
		coverage = 1 - coverage
	}
	opacity := mask.Opacity
	if opacity <= 0 {
		opacity = 1
	}
	return clampUnit(coverage * clampUnit(opacity))
}

// ShaderKind identifies a closed, validated pixel shading operation.
type ShaderKind uint8

const (
	ShaderVignette ShaderKind = iota + 1
	ShaderScanlines
	ShaderPixelate
	ShaderChromaticAberration
	ShaderTint
)

// ShaderOperation is one bounded step in a custom shader program.
type ShaderOperation struct {
	Kind      ShaderKind
	Strength  float32 // 0..1
	Radius    float32 // DIP: vignette falloff extent, pixelate cell size, chroma offset
	Frequency float32 // scanline cycles per DIP (or tint amount fallback)
	Phase     float32
	Color     Color
}

// CustomShader is a declarative, data-only shader program. The closed
// operation set keeps performance and platform behavior controlled while
// allowing composition and parameter animation.
type CustomShader struct {
	Operations []ShaderOperation
}

// Normalize clamps operation parameters into their valid ranges and drops
// invalid or zero-strength operations.
func (s CustomShader) Normalize() CustomShader {
	if len(s.Operations) == 0 {
		return CustomShader{}
	}
	out := CustomShader{Operations: make([]ShaderOperation, 0, len(s.Operations))}
	for _, op := range s.Operations {
		if op.Kind < ShaderVignette || op.Kind > ShaderTint {
			continue
		}
		op.Strength = clampUnit(op.Strength)
		if op.Strength <= 0 {
			continue
		}
		op.Radius = max(op.Radius, 0)
		op.Frequency = max(op.Frequency, 0)
		out.Operations = append(out.Operations, op)
	}
	return out
}

// Clone returns a detached copy of the normalized shader.
func (s *CustomShader) Clone() *CustomShader {
	if s == nil {
		return nil
	}
	norm := s.Normalize()
	if len(norm.Operations) == 0 {
		return nil
	}
	return &norm
}

// LayerOptions configures an isolated composition layer.
type LayerOptions struct {
	BlendMode  BlendMode
	Mask       *ViewMask
	MaskBounds Rect
	// SeedBackdrop copies the current parent surface into the isolated layer
	// before drawing so backdrop filters inside the layer can sample it.
	SeedBackdrop bool
}

// LayerCanvas is an optional Canvas capability for isolated layer
// composition. Between BeginLayer and EndLayer all drawing is directed to a
// transparent layer; EndLayer applies the mask and composites the layer onto
// the parent using BlendMode.
type LayerCanvas interface {
	BeginLayer(bounds Rect, options LayerOptions)
	EndLayer()
}

// ShaderCanvas is an optional Canvas capability for applying a controlled
// CustomShader to the current isolated layer. It must be paired with
// LayerCanvas for node-level effects.
type ShaderCanvas interface {
	ApplyShader(bounds Rect, shader CustomShader)
}

// SupportsProjectiveTransforms reports whether the canvas consumes planar
// homography transforms directly rather than an affine approximation.
func SupportsProjectiveTransforms(c Canvas) bool {
	if c == nil {
		return false
	}
	_, ok := c.(ProjectiveTransformCanvas)
	return ok
}

// SupportsBlendModes reports whether isolated blend layers are available.
func SupportsBlendModes(c Canvas) bool {
	if c == nil {
		return false
	}
	_, ok := c.(LayerCanvas)
	return ok
}

// SupportsMasks reports whether path and luminance layer masks are available.
func SupportsMasks(c Canvas) bool {
	return SupportsBlendModes(c)
}

// SupportsCustomShaders reports whether controlled custom shading is available.
func SupportsCustomShaders(c Canvas) bool {
	if c == nil {
		return false
	}
	_, layer := c.(LayerCanvas)
	_, shader := c.(ShaderCanvas)
	return layer && shader
}

// SetBlendMode sets how this View's isolated layer composites with its parent.
func (v *View) SetBlendMode(mode BlendMode) *View {
	if v == nil {
		return nil
	}
	if mode > BlendExclusion {
		mode = BlendNormal
	}
	if v.blendMode == mode {
		return v
	}
	v.blendMode = mode
	v.RequestComposition()
	return v
}

// BlendMode returns the current layer blend mode.
func (v *View) BlendMode() BlendMode {
	if v == nil {
		return BlendNormal
	}
	return v.blendMode
}

// SetMask assigns an optional path/luminance mask to this View.
func (v *View) SetMask(mask *ViewMask) *View {
	if v == nil {
		return nil
	}
	v.mask = mask.Clone()
	v.RequestComposition()
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	return v
}

// Mask returns a copy of the current mask description.
func (v *View) Mask() *ViewMask {
	if v == nil {
		return nil
	}
	return v.mask.Clone()
}

// SetShader assigns an optional controlled shader program to this View.
func (v *View) SetShader(shader *CustomShader) *View {
	if v == nil {
		return nil
	}
	v.shader = shader.Clone()
	v.RequestComposition()
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	return v
}

// Shader returns a copy of the current controlled shader program.
func (v *View) Shader() *CustomShader {
	if v == nil {
		return nil
	}
	return v.shader.Clone()
}

// BlendChannel applies a blend function to one non-premultiplied channel.
func blendChannel(mode BlendMode, cb, cs float32) float32 {
	switch mode {
	case BlendMultiply:
		return cb * cs
	case BlendScreen:
		return cb + cs - cb*cs
	case BlendOverlay:
		if cb <= 0.5 {
			return 2 * cb * cs
		}
		return 1 - 2*(1-cb)*(1-cs)
	case BlendSoftLight:
		if cs <= 0.5 {
			return cb - (1-2*cs)*cb*(1-cb)
		}
		var d float32
		if cb <= 0.25 {
			d = ((16*cb-12)*cb + 4) * cb
		} else {
			d = float32(math.Sqrt(float64(cb)))
		}
		return cb + (2*cs-1)*(d-cb)
	case BlendHardLight:
		if cs <= 0.5 {
			return 2 * cb * cs
		}
		return 1 - 2*(1-cb)*(1-cs)
	case BlendDarken:
		return min(cb, cs)
	case BlendLighten:
		return max(cb, cs)
	case BlendDifference:
		return absf(cb - cs)
	case BlendExclusion:
		return cb + cs - 2*cb*cs
	default:
		return cs
	}
}

// BlendColor composites src over dst using W3C source-over with the selected
// separable blend function. Inputs and output are straight-alpha RGBA. This is
// the shared reference formula used by headless and platform renderers.
func BlendColor(mode BlendMode, dst, src Color) Color {
	as := float32(src.A) / 255
	ab := float32(dst.A) / 255
	if as <= 0 {
		return dst
	}
	ao := as + ab*(1-as)
	if ao <= 0 {
		return Color{}
	}
	blend := func(cb, cs uint8) uint8 {
		b := float32(cb) / 255
		s := float32(cs) / 255
		blended := blendChannel(mode, b, s)
		f := ((1-ab)*as*s + ab*((1-as)*b+as*blended)) / ao
		if f < 0 {
			f = 0
		} else if f > 1 {
			f = 1
		}
		return uint8(f*255 + 0.5)
	}
	return Color{
		R: blend(dst.R, src.R),
		G: blend(dst.G, src.G),
		B: blend(dst.B, src.B),
		A: uint8(ao*255 + 0.5),
	}
}

// String returns the canonical name of a shader operation.
func (k ShaderKind) String() string {
	switch k {
	case ShaderVignette:
		return "vignette"
	case ShaderScanlines:
		return "scanlines"
	case ShaderPixelate:
		return "pixelate"
	case ShaderChromaticAberration:
		return "chromaticAberration"
	case ShaderTint:
		return "tint"
	default:
		return "unknown"
	}
}

// ParseShaderKind parses a canonical shader operation name.
func ParseShaderKind(value string) (ShaderKind, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "vignette":
		return ShaderVignette, nil
	case "scanlines":
		return ShaderScanlines, nil
	case "pixelate":
		return ShaderPixelate, nil
	case "chromaticaberration", "chromatic_aberration":
		return ShaderChromaticAberration, nil
	case "tint":
		return ShaderTint, nil
	default:
		return 0, fmt.Errorf("view: unsupported shader operation %q", value)
	}
}
