package tessellate

import (
	"math"
	"testing"

	"github.com/chuccp/go-view/view"
)

func triangleArea(t Triangle) float64 {
	a, b, c := t[0], t[1], t[2]
	return math.Abs(float64((b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X))) / 2
}

func totalArea(triangles []Triangle) float64 {
	var area float64
	for _, t := range triangles {
		area += triangleArea(t)
	}
	return area
}

func TestFillRectangle(t *testing.T) {
	triangles := Fill(view.NewPath().AddRect(view.Rect{Right: 10, Bottom: 10}))
	if len(triangles) == 0 {
		t.Fatal("no triangles")
	}
	if area := totalArea(triangles); math.Abs(area-100) > 0.5 {
		t.Fatalf("area = %v", area)
	}
}

func TestFillImplicitClose(t *testing.T) {
	triangles := Fill(view.NewPath().MoveTo(0, 0).LineTo(10, 0).LineTo(10, 10))
	if area := totalArea(triangles); math.Abs(area-50) > 0.5 {
		t.Fatalf("area = %v", area)
	}
}

func TestFillHoleWinding(t *testing.T) {
	path := view.NewPath().AddRect(view.Rect{Right: 10, Bottom: 10})
	// Opposite orientation to AddRect creates a nonzero-winding hole.
	path.MoveTo(2, 2).LineTo(2, 8).LineTo(8, 8).LineTo(8, 2).Close()
	triangles := Fill(path)
	if area := totalArea(triangles); math.Abs(area-64) > 0.5 {
		t.Fatalf("hole area = %v", area)
	}

	sameWinding := view.NewPath().
		AddRect(view.Rect{Right: 10, Bottom: 10}).
		AddRect(view.Rect{Left: 2, Top: 2, Right: 8, Bottom: 8})
	if area := totalArea(Fill(sameWinding)); math.Abs(area-100) > 0.5 {
		t.Fatalf("same-winding area = %v", area)
	}
}

func TestFillSelfIntersection(t *testing.T) {
	path := view.NewPath().
		MoveTo(0, 0).
		LineTo(10, 10).
		LineTo(10, 0).
		LineTo(0, 10).
		Close()
	if area := totalArea(Fill(path)); math.Abs(area-50) > 1 {
		t.Fatalf("bowtie area = %v", area)
	}
}

func TestFillCurves(t *testing.T) {
	path := view.NewPath().
		MoveTo(0, 10).
		QuadTo(5, -10, 10, 10).
		Close()
	if area := totalArea(Fill(path)); area < 60 || area > 75 {
		t.Fatalf("curve area = %v", area)
	}
}

func TestStrokeSegment(t *testing.T) {
	path := view.NewPath().MoveTo(0, 0).LineTo(10, 0)
	triangles := Stroke(path, 2, view.LineCapButt, view.LineJoinMiter)
	if area := totalArea(triangles); math.Abs(area-20) > 0.01 {
		t.Fatalf("segment area = %v", area)
	}
}

func TestStrokeCaps(t *testing.T) {
	path := view.NewPath().MoveTo(0, 0).LineTo(10, 0)
	square := Stroke(path, 2, view.LineCapSquare, view.LineJoinMiter)
	if area := totalArea(square); math.Abs(area-24) > 0.01 {
		t.Fatalf("square cap area = %v", area)
	}
	round := Stroke(path, 2, view.LineCapRound, view.LineJoinMiter)
	if area := totalArea(round); area < 25 || area > 27 {
		t.Fatalf("round cap area = %v", area)
	}
	for _, triangle := range round {
		for _, point := range triangle {
			if point.X < -1.01 || point.X > 11.01 || point.Y < -1.01 || point.Y > 1.01 {
				t.Fatalf("round cap point outside bounds: %+v", point)
			}
		}
	}
}

func TestStrokeRectangleHasMiterCorners(t *testing.T) {
	triangles := Stroke(
		view.NewPath().AddRect(view.Rect{Right: 10, Bottom: 10}),
		2,
		view.LineCapButt,
		view.LineJoinMiter,
	)
	if len(triangles) == 0 {
		t.Fatal("no stroke triangles")
	}
	maxX, maxY := float32(-1000), float32(-1000)
	for _, triangle := range triangles {
		for _, point := range triangle {
			maxX = max(maxX, point.X)
			maxY = max(maxY, point.Y)
		}
	}
	if maxX < 10.9 || maxY < 10.9 {
		t.Fatalf("miter corners missing: max=%v,%v", maxX, maxY)
	}
}

func TestTessellationRespectsLimit(t *testing.T) {
	// A dense circle should still produce a bounded triangle set.
	path := view.NewPath().AddCircle(100, 100, 100)
	triangles := Fill(path)
	if len(triangles) == 0 || len(triangles) > MaxTriangles {
		t.Fatalf("triangle count = %d", len(triangles))
	}
}
