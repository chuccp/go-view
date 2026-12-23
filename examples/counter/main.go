package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

//go:embed res
var assets embed.FS

type MainWindow struct {
	ctx *goview.Context

	count int
	label *view.TextView
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := ctx.GetContentViewLayout("main")
	label, ok := root.FindViewByName[view.TextView]("count")
	if !ok {
		panic("count TextView not found")
	}
	w.label = label
	button, ok := root.FindViewByName[view.Button]("add")
	if !ok {
		panic("add Button not found")
	}
	button.OnClick(func(*view.Event) {
		w.count++
		w.label.SetText(fmt.Sprintf("点击次数：%d", w.count))
	})
}

func main() {
	res, err := fs.Sub(assets, "res")
	if err != nil {
		log.Fatal(err)
	}
	err = goview.New(
		goview.WithTitle("go-view counter"),
		goview.WithSize(460, 320),
		goview.WithResourceFS(res),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
