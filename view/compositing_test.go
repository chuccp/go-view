package view

import (
	"math"
	"testing"
)

func TestProjectiveMatrixMultiplyInvertAndTransform(t *testing.T) {
	h := IdentityProjectiveMatrix()
	if !h.IsAffine() || !h.IsIdentity() {
		t.Fatal("identity homography misclassified")
	}
	// Build an affine skew and a perspective term, then verify inverse round-trip.
	perspective := ProjectiveMatrix{
		A: 1, B: 0.25, C: 10,
		D: 0, E: 1, F: 0,
		G: 0.002, H: 0, I: 1,
	}
	x, y := perspective.TransformPoint(30, 20)
	back, ok := perspective.Invert()
	if !ok {
		t.Fatal("homography unexpectedly singular")
	}
	rx, ry := back.TransformPoint(x, y)
	if math.Abs(float64(rx-30)) > 0.01 || math.Abs(float64(ry-20)) > 0.01 {
		t.Fatalf("inverse round-trip = (%v,%v), want (30,20)", rx, ry)
	}
	aff := perspective.AffineApproximation()
	ax, _ := aff.TransformPoint(30, 20)
	if math.Abs(float64(ax-44.341)) > 0.1 {
		t.Fatalf("affine approximation x = %v, want about 44.34", ax)
	}
}

func TestViewSkewAndPerspectiveSettersAndCapabilities(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewFrameLayout(ctx)
	root.SetSize(120, 80)
	child := NewView(ctx)
	child.SetSize(40, 40)
	child.SetSkew(12, -6)
	root.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{partial: true})
	scene := host.LastFrameScene()
	if scene == nil {
		t.Fatal("missing frame scene")
	}
	if scene.UnsupportedCapabilities().ProjectiveTransforms {
		t.Fatal("affine skew should not require projective capability")
	}
	if len(root.children) == 0 || child.Transform().SkewX != 12 || child.Transform().SkewY != -6 {
		t.Fatalf("skew transform not stored: %+v", child.Transform())
	}

	child.SetPerspective(100)
	child.SetRotateY(30)
	host.Paint(&fakeCanvas{partial: true})
	scene = host.LastFrameScene()
	required := scene.RequiredCapabilities()
	if !required.ProjectiveTransforms {
		t.Fatalf("perspective was not reported as required: %+v", required)
	}
	if !scene.UnsupportedCapabilities().ProjectiveTransforms {
		t.Fatalf("plain canvas did not report perspective unsupported: %+v", scene.UnsupportedCapabilities())
	}
	if missing := scene.UnsupportedCapabilitiesFor(&projectiveTestCanvas{}); !missing.Empty() {
		t.Fatalf("projective canvas reported missing features: %+v", missing)
	}
}

func TestCompositingCapabilitiesAndMaskHitTesting(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	root := NewFrameLayout(ctx)
	root.SetSize(100, 100)

	child := NewView(ctx)
	child.SetSize(60, 60)
	path := NewPath().MoveTo(0, 0).LineTo(60, 0).LineTo(0, 60).Close()
	child.SetBlendMode(BlendScreen)
	child.SetMask(&ViewMask{Path: path})
	child.SetShader(&CustomShader{Operations: []ShaderOperation{
		{Kind: ShaderVignette, Strength: 0.8, Radius: 20},
	}})
	root.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{partial: true})
	scene := host.LastFrameScene()
	required := scene.RequiredCapabilities()
	if !required.BlendModes || !required.PathMasks || !required.CustomShaders {
		t.Fatalf("compositing requirements = %+v", required)
	}
	unsupported := scene.UnsupportedCapabilities()
	if !unsupported.BlendModes || !unsupported.PathMasks || !unsupported.CustomShaders {
		t.Fatalf("compositing unsupported = %+v", unsupported)
	}
	if missing := scene.UnsupportedCapabilitiesFor(&compositingTestCanvas{}); !missing.Empty() {
		t.Fatalf("capable canvas reported missing features: %+v", missing)
	}
	if scene.Partial || !host.LastFrameTelemetry().FullRedraw {
		t.Fatal("compositing scene did not force a full redraw")
	}
	if MaskCoverage(&ViewMask{Path: path}, 60, 60, 5, 5) < 0.99 {
		t.Fatal("path mask did not cover inside point")
	}
	if MaskCoverage(&ViewMask{Path: path}, 60, 60, 50, 50) != 0 {
		t.Fatal("path mask unexpectedly covered outside point")
	}
	inverted := MaskCoverage(&ViewMask{Path: path, Invert: true}, 60, 60, 50, 50)
	if inverted != 1 {
		t.Fatalf("inverted mask outside = %v, want 1", inverted)
	}
}

func TestParseBlendModeAndCustomShaderErrorReporting(t *testing.T) {
	mode, err := ParseBlendMode("Soft_Light")
	if err != nil || mode != BlendSoftLight {
		t.Fatalf("ParseBlendMode(Soft_Light) = %v, %v", mode, err)
	}
	if _, err := ParseBlendMode("bogus"); err == nil {
		t.Fatal("unknown blend mode did not error")
	}
	shader, err := parseCustomShaderAttr("vignette:0.5:12;tint:1:0:0:0:#ff0000")
	if err != nil || len(shader.Operations) != 2 {
		t.Fatalf("parse custom shader = %+v, %v", shader, err)
	}
	if _, err := parseCustomShaderAttr("unknown:1"); err == nil {
		t.Fatal("unknown shader operation did not error")
	}
}

// Test capability helpers directly with a minimal Canvas implementation.
type projectiveTestCanvas struct{ fakeCanvas }

func (c *projectiveTestCanvas) TransformProjective(ProjectiveMatrix) {}

type compositingTestCanvas struct{ fakeCanvas }

func (c *compositingTestCanvas) TransformProjective(ProjectiveMatrix) {}
func (c *compositingTestCanvas) BeginLayer(Rect, LayerOptions)        {}
func (c *compositingTestCanvas) EndLayer()                            {}
func (c *compositingTestCanvas) ApplyShader(Rect, CustomShader)       {}
