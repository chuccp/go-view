// Command goview-partial measures a large static scene with one small view
// invalidated per display frame.
package main

import (
	"fmt"
	"runtime"
	"time"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/benchmarks/internal/harness"
	"github.com/chuccp/go-view/view"
)

const (
	partialRows = 30
	partialCols = 20
)

type pulseCell struct {
	*view.View
	value int
}

func newPulseCell(ctx view.Context) *pulseCell {
	cell := &pulseCell{}
	cell.View = view.NewCustomView(ctx, cell)
	cell.SetSize(40, 20)
	return cell
}

func (c *pulseCell) SetValue(value int) {
	if c == nil || c.value == value {
		return
	}
	c.value = value
	c.Invalidate()
}

func (c *pulseCell) DrawContent(v *view.View, canvas view.Canvas, bounds view.Rect) {
	canvas.DrawText(
		fmt.Sprintf("%02d", c.value%100),
		bounds.Left+10,
		bounds.Top+15,
		view.Paint{Color: view.RGB(16, 16, 16), TextSize: 11},
	)
}

type benchmarkWindow struct {
	ctx    *goview.Context
	pulse  *pulseCell
	frame  int
	runner harness.Runner
	state  *view.DisplayState[int]
}

func (w *benchmarkWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	for row := 0; row < partialRows; row++ {
		line := view.NewLinearLayout(ctx, view.Horizontal)
		for col := 0; col < partialCols; col++ {
			cell := view.NewFrameLayout(ctx)
			cell.SetSize(40, 20)
			cell.SetGravity(view.GravityCenter)
			if row == partialRows/2 && col == partialCols/2 {
				w.pulse = newPulseCell(ctx)
				cell.AddView(w.pulse)
			} else {
				label := view.NewTextView(ctx, fmt.Sprintf("%d", (row*partialCols+col)%10))
				label.SetTextSize(10)
				label.SetGravity(view.GravityCenter)
				label.SetTextColor(view.RGB(90, 92, 100))
				cell.AddView(label)
			}
			if (row+col)%2 == 0 {
				cell.SetBackgroundColor(view.RGB(244, 245, 247))
			} else {
				cell.SetBackgroundColor(view.RGB(232, 234, 238))
			}
			line.AddView(cell)
		}
		root.AddView(line)
	}
	ctx.SetContentView(root)
	w.state = view.NewDisplayState(root.View, func(action int) {
		if action == 2 {
			ctx.Finish()
			return
		}
		w.step()
	})
	if harness.AutoStart() {
		w.runner.Begin(func() { w.state.Store(1) })
	}
}

func (w *benchmarkWindow) OnActivate() {
	w.runner.Begin(func() { w.state.Store(1) })
}

func (w *benchmarkWindow) step() {
	now := time.Now()
	w.frame++
	w.pulse.SetValue(w.frame)
	if w.runner.Record(now, w.ctx.GetWindow().FrameTelemetry()) {
		w.state.Store(1)
		return
	}
	w.runner.Finish(now, func() { w.state.Store(2) })
}

func main() {
	runtime.LockOSThread()
	window := &benchmarkWindow{}
	if err := goview.New(
		goview.WithTitle("go-view partial update benchmark"),
		goview.WithSize(800, 600),
		goview.WithRootWindow(func() goview.Window { return window }),
	).Run(); err != nil {
		panic(err)
	}
}
