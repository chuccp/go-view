package main

import (
	"embed"
	"io/fs"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

//go:embed res
var assets embed.FS

type MainWindow struct{}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := ctx.GetContentViewLayout("main")
	rich, ok := root.FindViewByName[view.RichTextEditor]("rich")
	if !ok {
		panic("RichTextEditor not found")
	}
	rich.SetSpans([]view.RichTextSpan{
		{Text: "Bold", Style: view.RichTextStyle{Bold: true}},
		{Text: " titles, ", Style: view.RichTextStyle{}},
		{Text: "italic", Style: view.RichTextStyle{Italic: true}},
		{Text: " emphasis and ", Style: view.RichTextStyle{}},
		{Text: "underlined", Style: view.RichTextStyle{Underline: true}},
		{Text: " runs can be edited inline.", Style: view.RichTextStyle{}},
	})
	markdown, ok := root.FindViewByName[view.MarkdownView]("markdown")
	if !ok {
		panic("Markdown view not found")
	}
	markdown.OnLinkClick(func(_, url string) {
		if shell, ok := ctx.GetAdapter[goview.Shell](); ok {
			_ = shell.OpenExternal(url)
		}
	})
}

func main() {
	res, err := fs.Sub(assets, "res")
	if err != nil {
		log.Fatal(err)
	}
	err = goview.New(
		goview.WithTitle("go-view content controls"),
		goview.WithSize(1040, 820),
		goview.WithTheme(view.DarkTheme()),
		goview.WithResourceFS(res),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
