//go:build darwin

package cocoa

import (
	"slices"

	"github.com/chuccp/go-view/view"
)

func (r *metalRenderer) pendingDamage(state *metalDrawableState) ([]view.Rect, bool, bool) {
	if r == nil || state == nil {
		return nil, false, false
	}
	var rects []view.Rect
	for _, damage := range r.damage {
		if damage.generation <= state.appliedGeneration {
			continue
		}
		if damage.full {
			return nil, true, true
		}
		rects = append(rects, damage.rects...)
	}
	rects = mergeMetalRects(rects, 8)
	return rects, false, len(rects) > 0
}

func (r *metalRenderer) compactDamage() {
	if r == nil || len(r.drawables) == 0 || len(r.damage) == 0 {
		return
	}
	minGeneration := ^uint64(0)
	for _, state := range r.drawables {
		if state.appliedGeneration < minGeneration {
			minGeneration = state.appliedGeneration
		}
	}
	r.damage = slices.DeleteFunc(r.damage, func(damage metalDamage) bool {
		return damage.generation <= minGeneration
	})
}

func intersectMetalRect(a, b view.Rect) view.Rect {
	a.Left = max(a.Left, b.Left)
	a.Top = max(a.Top, b.Top)
	a.Right = min(a.Right, b.Right)
	a.Bottom = min(a.Bottom, b.Bottom)
	if a.Right < a.Left {
		a.Right = a.Left
	}
	if a.Bottom < a.Top {
		a.Bottom = a.Top
	}
	return a
}

func unionMetalRect(a, b view.Rect) view.Rect {
	a.Left = min(a.Left, b.Left)
	a.Top = min(a.Top, b.Top)
	a.Right = max(a.Right, b.Right)
	a.Bottom = max(a.Bottom, b.Bottom)
	return a
}

func unionMetalRects(rects []view.Rect) view.Rect {
	if len(rects) == 0 {
		return view.Rect{}
	}
	result := rects[0]
	for _, rect := range rects[1:] {
		result = unionMetalRect(result, rect)
	}
	return result
}

func metalRectEmpty(rect view.Rect) bool {
	return rect.Right <= rect.Left || rect.Bottom <= rect.Top
}

func metalRectArea(rect view.Rect) float32 {
	return max(0, rect.Right-rect.Left) * max(0, rect.Bottom-rect.Top)
}

func mergeMetalRects(rects []view.Rect, limit int) []view.Rect {
	merged := make([]view.Rect, 0, len(rects))
	for _, rect := range rects {
		merged = appendMetalRect(merged, rect, limit)
	}
	return merged
}

func appendMetalRect(rects []view.Rect, rect view.Rect, limit int) []view.Rect {
	if metalRectEmpty(rect) {
		return rects
	}
	rects = append(rects, rect)
	for i := 0; i < len(rects); i++ {
		for j := i + 1; j < len(rects); j++ {
			a, b := rects[i], rects[j]
			if a.Left > b.Right || b.Left > a.Right ||
				a.Top > b.Bottom || b.Top > a.Bottom {
				continue
			}
			rects[i] = unionMetalRect(a, b)
			rects = append(rects[:j], rects[j+1:]...)
			j--
		}
	}
	if limit <= 0 {
		return rects
	}
	for len(rects) > limit {
		bestI, bestJ := 0, 1
		bestAdded := metalRectArea(unionMetalRect(rects[0], rects[1])) -
			metalRectArea(rects[0]) - metalRectArea(rects[1])
		for i := 0; i < len(rects); i++ {
			for j := i + 1; j < len(rects); j++ {
				added := metalRectArea(unionMetalRect(rects[i], rects[j])) -
					metalRectArea(rects[i]) - metalRectArea(rects[j])
				if added < bestAdded {
					bestI, bestJ, bestAdded = i, j, added
				}
			}
		}
		rects[bestI] = unionMetalRect(rects[bestI], rects[bestJ])
		rects = append(rects[:bestJ], rects[bestJ+1:]...)
	}
	return rects
}

func nearMetal(a, b float32) bool {
	difference := a - b
	return difference > -0.01 && difference < 0.01
}
