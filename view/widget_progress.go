package view

import (
	"sync"
	"time"
)

// ProgressBar displays determinate or indeterminate progress.
type ProgressBar struct {
	*View
	mu            sync.RWMutex
	max           float32
	value         float32
	indeterminate bool
	phase         float32
	animating     bool
}

// NewProgressBar creates a progress bar with max 100.
func NewProgressBar(ctx Context) *ProgressBar {
	p := &ProgressBar{max: 100}
	p.View = NewCustomView(ctx, p)
	p.SetHeight(8)
	p.SetAccessibilityRole(AccessibilityGroup)
	return p
}

// SetMax changes the maximum value.
func (p *ProgressBar) SetMax(maximum float32) *ProgressBar {
	if p == nil || maximum <= 0 {
		return p
	}
	p.mu.Lock()
	p.max = maximum
	p.value = clampFloat(p.value, 0, maximum)
	p.mu.Unlock()
	p.requestStateRefresh(false)
	return p
}

// SetValue changes the current value.
func (p *ProgressBar) SetValue(value float32) *ProgressBar {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	p.value = clampFloat(value, 0, p.max)
	p.mu.Unlock()
	p.requestStateRefresh(false)
	return p
}

// Value returns the current value.
func (p *ProgressBar) Value() float32 {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.value
}

// SetIndeterminate toggles indeterminate animation.
func (p *ProgressBar) SetIndeterminate(indeterminate bool) *ProgressBar {
	if p == nil {
		return p
	}
	p.mu.Lock()
	if p.indeterminate == indeterminate {
		p.mu.Unlock()
		return p
	}
	p.indeterminate = indeterminate
	uiThread := p.ctx != nil && p.ctx.IsUIThread()
	p.mu.Unlock()
	if indeterminate && uiThread {
		p.startAnimation()
	} else if uiThread {
		p.mu.Lock()
		p.animating = false
		p.mu.Unlock()
		p.StopAnimation()
	}
	p.requestStateRefresh(false)
	return p
}

// IsIndeterminate reports whether progress is indeterminate.
func (p *ProgressBar) IsIndeterminate() bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.indeterminate
}

// OnAttachedToWindow starts indeterminate animation.
func (p *ProgressBar) OnAttachedToWindow(*View) {
	if p != nil && p.IsIndeterminate() {
		p.startAnimation()
	}
}

// OnDetachedFromWindow stops indeterminate animation.
func (p *ProgressBar) OnDetachedFromWindow(*View) {
	if p != nil {
		p.mu.Lock()
		p.animating = false
		p.mu.Unlock()
		p.StopAnimation()
	}
}

func (p *ProgressBar) startAnimation() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.animating {
		p.mu.Unlock()
		return
	}
	p.animating = true
	p.mu.Unlock()
	if !p.StartAnimation() {
		p.mu.Lock()
		p.animating = false
		p.mu.Unlock()
	}
}

// AdvanceFrame advances the indeterminate phase.
func (p *ProgressBar) AdvanceFrame(_ *View, frame FrameTime) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.indeterminate {
		p.animating = false
		return false
	}
	p.phase += float32(frame.Delta) / float32(900*time.Millisecond)
	if p.phase >= 1 {
		p.phase -= 1
	}
	return true
}

// FinishFrameAnimation commits the stopped indeterminate visual.
func (p *ProgressBar) FinishFrameAnimation(_ *View, _ AnimationFinishReason) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.animating = false
	p.mu.Unlock()
	p.requestStateRefresh(false)
}

// DrawContent implements Drawer.
func (p *ProgressBar) DrawContent(v *View, c Canvas, bounds Rect) {
	if p == nil || v == nil || c == nil {
		return
	}
	theme := v.Theme()
	colors := theme.Colors
	if colors.Primary.A == 0 {
		colors.Primary = theme.Accent
	}
	if colors.SurfaceVariant.A == 0 {
		colors.SurfaceVariant = theme.Border
	}
	radius := min(bounds.Height()/2, 4)
	c.DrawRoundRect(bounds, radius, Paint{Color: colors.SurfaceVariant})
	p.mu.RLock()
	indeterminate := p.indeterminate
	phase := p.phase
	value := p.value
	maximum := p.max
	p.mu.RUnlock()
	fill := bounds
	if indeterminate {
		width := bounds.Width() * 0.28
		left := (bounds.Width()+width)*phase - width
		fill.Left = max(bounds.Left, left)
		fill.Right = min(bounds.Right, left+width)
	} else {
		fill.Right = bounds.Left + bounds.Width()*value/maximum
	}
	if fill.Right > fill.Left {
		c.DrawRoundRect(fill, radius, Paint{Color: colors.Primary})
	}
}
