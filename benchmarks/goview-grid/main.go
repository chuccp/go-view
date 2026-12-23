// Command goview-grid measures the same 600-cell dashboard scene as MyGo's
// grid benchmark. The benchmark appears in benchmarks/README.md.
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
	gridRows = 30
	gridCols = 20
)

type gridCell struct {
	box   *view.FrameLayout
	label *view.TextView
}

type benchmarkWindow struct {
	ctx    *goview.Context
	cells  []gridCell
	frame  int
	runner harness.Runner
	state  *view.DisplayState[int]
}

func cellValue(cell, frame int) float64 {
	return float64((cell*7919+frame*31)%100000) / 100
}

func cellColor(value float64) view.Color {
	switch {
	case value < 333:
		return view.RGB(0xf6, 0xc9, 0xc4)
	case value < 666:
		return view.RGB(0xf4, 0xe8, 0xb8)
	}
	return view.RGB(0xc6, 0xe9, 0xc8)
}

func (w *benchmarkWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	for range gridRows {
		line := view.NewLinearLayout(ctx, view.Horizontal)
		for range gridCols {
			cell := gridCell{box: view.NewFrameLayout(ctx)}
			cell.box.SetSize(40, 20)
			cell.box.SetGravity(view.GravityCenter)
			cell.box.SetBackgroundColor(cellColor(0))
			cell.label = view.NewTextView(ctx, "0.00")
			cell.label.SetTextSize(11)
			cell.label.SetTextColor(view.RGB(0x10, 0x10, 0x10))
			cell.label.SetGravity(view.GravityCenter)
			cell.box.AddView(cell.label)
			line.AddView(cell.box)
			w.cells = append(w.cells, cell)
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
	for i := range w.cells {
		value := cellValue(i, w.frame)
		w.cells[i].label.SetText(fmt.Sprintf("%.2f", value))
		w.cells[i].box.SetBackgroundColor(cellColor(value))
	}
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
		goview.WithTitle("go-view grid benchmark"),
		goview.WithSize(800, 600),
		goview.WithRootWindow(func() goview.Window { return window }),
	).Run(); err != nil {
		panic(err)
	}
}
