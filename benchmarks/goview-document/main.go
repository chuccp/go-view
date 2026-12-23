// Command goview-document runs the document benchmark used by benchmarks/README.md.
package main

import (
	"math"
	"runtime"
	"time"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/benchmarks/internal/harness"
	"github.com/chuccp/go-view/view"
)

var wordList = [...]string{
	"window", "button", "layout", "render", "scroll", "update", "shadow", "cursor",
	"memory", "thread", "signal", "bitmap", "stroke", "column", "editor", "kernel",
	"packet", "vector", "syntax", "buffer", "format", "cipher", "socket", "module",
	"branch", "commit", "server", "client", "screen", "pointer", "display", "palette",
}

type benchmarkWindow struct {
	ctx      *goview.Context
	scroll   *view.ScrollView
	markdown *view.MarkdownView
	frame    int
	runner   harness.Runner
	state    *view.DisplayState[int]
}

func (w *benchmarkWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	w.markdown = view.NewMarkdownView(ctx)
	source := ""
	for i := 0; i < 40; i++ {
		if i > 0 {
			source += "\n\n"
		}
		source += words(i+1, 70)
	}
	w.markdown.SetMarkdown(source)
	w.markdown.SetWidth(600)
	w.scroll = view.NewScrollView(ctx)
	w.scroll.Fill()
	w.scroll.AddView(w.markdown, view.LayoutParams{Width: 600, Height: view.WrapContent})
	ctx.SetContentView(w.scroll)
	w.state = view.NewDisplayState(w.scroll.View, func(action int) {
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
	width := float32(math.Round(600 + 150*math.Sin(float64(w.frame)/30)))
	w.markdown.SetWidth(width)
	w.markdown.Invalidate()
	if w.runner.Record(now, w.ctx.GetWindow().FrameTelemetry()) {
		w.state.Store(1)
		return
	}
	w.runner.Finish(now, func() { w.state.Store(2) })
}

func words(seed, count int) string {
	value := uint32(seed)
	var output []byte
	for i := 0; i < count; i++ {
		value = value*1103515245 + 12345
		if i > 0 {
			output = append(output, ' ')
		}
		output = append(output, wordList[(value>>16)%uint32(len(wordList))]...)
	}
	return string(output)
}

func main() {
	runtime.LockOSThread()
	window := &benchmarkWindow{}
	if err := goview.New(
		goview.WithTitle("go-view document benchmark"),
		goview.WithSize(800, 600),
		goview.WithRootWindow(func() goview.Window { return window }),
	).Run(); err != nil {
		panic(err)
	}
}
