package view

import "testing"

func TestDashedBorderState(t *testing.T) {
	v := &View{}
	v.SetDashedBorder(1.5, 4, 3, Hex("#AABBCC"))

	if !v.borderDashed || v.borderWidth != 1.5 || v.borderDash != 4 || v.borderGap != 3 {
		t.Fatalf("unexpected dashed border state: %+v", v)
	}

	v.SetBorder(2, Hex("#112233"))
	if v.borderDashed || v.borderWidth != 2 {
		t.Fatalf("solid border did not clear dashed state: %+v", v)
	}
}

func TestRoundedOutlinePointsStayInsideBounds(t *testing.T) {
	r := Rect{Left: 10, Top: 20, Right: 110, Bottom: 80}
	points := roundedOutlinePoints(r, 12)
	if len(points) < 20 {
		t.Fatalf("roundedOutlinePoints returned %d points", len(points))
	}
	for _, p := range points {
		if p.X < r.Left || p.X > r.Right || p.Y < r.Top || p.Y > r.Bottom {
			t.Fatalf("point %+v outside bounds %+v", p, r)
		}
	}
}
