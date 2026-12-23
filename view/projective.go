package view

import "math"

// ProjectiveMatrix is a 3x3 planar homography used for arbitrary 2D and
// perspective transforms. Points are transformed as:
//
//	x' = (A*x + C*y + E) / (G*x + H*y + I)
//	y' = (B*x + D*y + F) / (G*x + H*y + I)
type ProjectiveMatrix struct {
	A, B, C float32
	D, E, F float32
	G, H, I float32
}

// IdentityProjectiveMatrix returns the identity homography.
func IdentityProjectiveMatrix() ProjectiveMatrix {
	return ProjectiveMatrix{A: 1, E: 1, I: 1}
}

// ProjectiveFromMatrix embeds an affine Matrix into a homography.
func ProjectiveFromMatrix(m Matrix) ProjectiveMatrix {
	return ProjectiveMatrix{
		A: m.A, B: m.C, C: m.E,
		D: m.B, E: m.D, F: m.F,
		I: 1,
	}
}

// IsIdentity reports whether p is exactly the identity homography.
func (p ProjectiveMatrix) IsIdentity() bool {
	return p == IdentityProjectiveMatrix()
}

// IsAffine reports whether p contains only an affine transform.
func (p ProjectiveMatrix) IsAffine() bool {
	return absf(p.G) < 1e-5 && absf(p.H) < 1e-5 && absf(p.I-1) < 1e-5
}

// Multiply returns the homography that applies p first and next second.
// Multiply returns the homography that applies next first and p second.
func (p ProjectiveMatrix) Multiply(next ProjectiveMatrix) ProjectiveMatrix {
	return ProjectiveMatrix{
		A: p.A*next.A + p.B*next.D + p.C*next.G,
		B: p.A*next.B + p.B*next.E + p.C*next.H,
		C: p.A*next.C + p.B*next.F + p.C*next.I,
		D: p.D*next.A + p.E*next.D + p.F*next.G,
		E: p.D*next.B + p.E*next.E + p.F*next.H,
		F: p.D*next.C + p.E*next.F + p.F*next.I,
		G: p.G*next.A + p.H*next.D + p.I*next.G,
		H: p.G*next.B + p.H*next.E + p.I*next.H,
		I: p.G*next.C + p.H*next.F + p.I*next.I,
	}
}

// TransformPoint applies p to one point. When the homogeneous denominator is
// near zero the point is treated as unreachable and a remote coordinate is
// returned so conservative bounds never collapse.
func (p ProjectiveMatrix) TransformPoint(x, y float32) (float32, float32) {
	w := p.G*x + p.H*y + p.I
	if absf(w) < 1e-5 {
		const far float32 = 1e6
		if x < 0 {
			x = -far
		} else {
			x = far
		}
		if y < 0 {
			y = -far
		} else {
			y = far
		}
		return p.A*x + p.B*y + p.C, p.D*x + p.E*y + p.F
	}
	inv := 1 / w
	return (p.A*x + p.B*y + p.C) * inv, (p.D*x + p.E*y + p.F) * inv
}

// TransformRect returns the axis-aligned bounds of the projected rectangle.
func (p ProjectiveMatrix) TransformRect(r Rect) Rect {
	x0, y0 := p.TransformPoint(r.Left, r.Top)
	x1, y1 := p.TransformPoint(r.Right, r.Top)
	x2, y2 := p.TransformPoint(r.Right, r.Bottom)
	x3, y3 := p.TransformPoint(r.Left, r.Bottom)
	return Rect{
		Left:   min(min(x0, x1), min(x2, x3)),
		Top:    min(min(y0, y1), min(y2, y3)),
		Right:  max(max(x0, x1), max(x2, x3)),
		Bottom: max(max(y0, y1), max(y2, y3)),
	}
}

// Invert returns the inverse homography.
func (p ProjectiveMatrix) Invert() (ProjectiveMatrix, bool) {
	det := p.A*(p.E*p.I-p.F*p.H) -
		p.B*(p.D*p.I-p.F*p.G) +
		p.C*(p.D*p.H-p.E*p.G)
	if absf(det) < 1e-9 {
		return ProjectiveMatrix{}, false
	}
	inv := 1 / det
	return ProjectiveMatrix{
		A: (p.E*p.I - p.F*p.H) * inv,
		B: (p.C*p.H - p.B*p.I) * inv,
		C: (p.B*p.F - p.C*p.E) * inv,
		D: (p.F*p.G - p.D*p.I) * inv,
		E: (p.A*p.I - p.C*p.G) * inv,
		F: (p.C*p.D - p.A*p.F) * inv,
		G: (p.D*p.H - p.E*p.G) * inv,
		H: (p.B*p.G - p.A*p.H) * inv,
		I: (p.A*p.E - p.B*p.D) * inv,
	}, true
}

// AffineApproximation returns the local linear approximation of p at the
// origin. Renderers without projective support use this as a documented
// degradation; the headless reference renderer consumes p directly.
func (p ProjectiveMatrix) AffineApproximation() Matrix {
	x0, y0 := p.TransformPoint(0, 0)
	x1, y1 := p.TransformPoint(1, 0)
	x2, y2 := p.TransformPoint(0, 1)
	return Matrix{
		A: x1 - x0, B: y1 - y0,
		C: x2 - x0, D: y2 - y0,
		E: x0, F: y0,
	}
}

func solveProjective(src, dst [4]Point) (ProjectiveMatrix, bool) {
	var a [8][9]float32
	for i := 0; i < 4; i++ {
		x, y := src[i].X, src[i].Y
		u, v := dst[i].X, dst[i].Y
		a[i*2] = [9]float32{x, y, 1, 0, 0, 0, -u * x, -u * y, u}
		a[i*2+1] = [9]float32{0, 0, 0, x, y, 1, -v * x, -v * y, v}
	}
	for col := 0; col < 8; col++ {
		pivot := col
		for row := col + 1; row < 8; row++ {
			if absf(a[row][col]) > absf(a[pivot][col]) {
				pivot = row
			}
		}
		if absf(a[pivot][col]) < 1e-8 {
			return ProjectiveMatrix{}, false
		}
		if pivot != col {
			a[pivot], a[col] = a[col], a[pivot]
		}
		inv := 1 / a[col][col]
		for j := col; j < 9; j++ {
			a[col][j] *= inv
		}
		for row := 0; row < 8; row++ {
			if row == col {
				continue
			}
			factor := a[row][col]
			if factor == 0 {
				continue
			}
			for j := col; j < 9; j++ {
				a[row][j] -= factor * a[col][j]
			}
		}
	}
	return ProjectiveMatrix{
		A: a[0][8], B: a[1][8], C: a[2][8],
		D: a[3][8], E: a[4][8], F: a[5][8],
		G: a[6][8], H: a[7][8], I: 1,
	}, true
}

func (t ViewTransform) hasExtendedProjection() bool {
	return t.SkewX != 0 || t.SkewY != 0 ||
		t.RotateX != 0 || t.RotateY != 0 || t.Perspective > 0
}

func (t ViewTransform) projectExtendedPoint(x, y, width, height float32) (float32, float32) {
	t = t.normalized()
	ox, oy := t.TransformOriginX*width, t.TransformOriginY*height
	px := (x - ox) * t.ScaleX
	py := (y - oy) * t.ScaleY
	if t.SkewX != 0 {
		px += float32(math.Tan(float64(t.SkewX)*math.Pi/180)) * py
	}
	if t.SkewY != 0 {
		py += float32(math.Tan(float64(t.SkewY)*math.Pi/180)) * px
	}
	if t.Rotation != 0 {
		r := float64(t.Rotation) * math.Pi / 180
		c, s := float32(math.Cos(r)), float32(math.Sin(r))
		px, py = c*px-s*py, s*px+c*py
	}
	// Convert the planar point to 3D, rotate around X then Y, and project.
	y1 := py * float32(math.Cos(float64(t.RotateX)*math.Pi/180))
	z1 := py * float32(math.Sin(float64(t.RotateX)*math.Pi/180))
	x2, y2, z2 := px, y1, z1
	if t.RotateY != 0 {
		r := float64(t.RotateY) * math.Pi / 180
		c, s := float32(math.Cos(r)), float32(math.Sin(r))
		x2 = px*c + z1*s
		z2 = -px*s + z1*c
	}
	if t.Perspective > 0 && z2 != 0 {
		w := 1 - z2/t.Perspective
		if absf(w) < 0.05 {
			if w < 0 {
				w = -0.05
			} else {
				w = 0.05
			}
		}
		x2 /= w
		y2 /= w
	}
	return x2 + ox + t.TranslationX, y2 + oy + t.TranslationY
}

func (t ViewTransform) projectiveMatrix(width, height float32) ProjectiveMatrix {
	t = t.normalized()
	if !t.hasExtendedProjection() {
		return ProjectiveFromMatrix(t.affineMatrix(width, height))
	}
	src := [4]Point{
		{X: 0, Y: 0},
		{X: width, Y: 0},
		{X: width, Y: height},
		{X: 0, Y: height},
	}
	var dst [4]Point
	for i, pt := range src {
		dst[i].X, dst[i].Y = t.projectExtendedPoint(pt.X, pt.Y, width, height)
	}
	if h, ok := solveProjective(src, dst); ok {
		return h
	}
	return ProjectiveFromMatrix(t.affineMatrix(width, height))
}

func (t ViewTransform) affineMatrix(width, height float32) Matrix {
	t = t.normalized()
	ox, oy := t.TransformOriginX*width, t.TransformOriginY*height
	m := TranslationMatrix(ox, oy).
		Multiply(ScaleMatrix(t.ScaleX, t.ScaleY)).
		Multiply(RotationMatrix(t.Rotation)).
		Multiply(TranslationMatrix(-ox, -oy))
	return m.Multiply(TranslationMatrix(t.TranslationX, t.TranslationY))
}

// ProjectiveTransformCanvas is an optional Canvas capability that accepts a
// planar homography and derives the perspective and skew transforms.
type ProjectiveTransformCanvas interface {
	TransformProjective(ProjectiveMatrix)
}

// ApplyProjectiveTransform applies p when supported, otherwise falls back to
// its local affine approximation. Capability reporting records the limitation.
func ApplyProjectiveTransform(c Canvas, p ProjectiveMatrix) {
	if c == nil {
		return
	}
	if pc, ok := c.(ProjectiveTransformCanvas); ok {
		pc.TransformProjective(p)
		return
	}
	c.Transform(p.AffineApproximation())
}
