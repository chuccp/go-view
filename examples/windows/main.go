package main

import (
	"fmt"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

type MainWindow struct {
	ctx    *goview.Context
	result *view.TextView
}

func (w *MainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(10)
	root.Padding(24)

	title := view.NewTextView(ctx, "多窗口示例")
	title.SetTextSize(20).SetBold(true)
	title.SetGravity(view.GravityCenter)
	root.AddView(title)

	w.result = view.NewTextView(ctx, "尚未返回结果")
	w.result.SetGravity(view.GravityCenter)
	root.AddView(w.result)

	defaultButton := view.NewButton(ctx, "打开子窗口（父窗口可见）")
	defaultButton.OnClick(func(*view.Event) { w.open(false) })
	root.AddView(defaultButton)

	hideButton := view.NewPrimaryButton(ctx, "打开子窗口并在返回时恢复")
	hideButton.OnClick(func(*view.Event) { w.open(true) })
	root.AddView(hideButton)

	rootButton := view.NewButton(ctx, "新建独立任务窗口")
	rootButton.OnClick(func(*view.Event) {
		w.ctx.StartRootWindow(goview.NewIntent(func() goview.Window { return &IndependentWindow{} }))
	})
	root.AddView(rootButton)

	ctx.SetContentView(root)
}

func (w *MainWindow) open(hideParent bool) {
	in := goview.NewIntent(func() goview.Window { return &ChildWindow{} })
	w.ctx.StartWindowForResult(in, func(result *goview.Result) {
		if result.Code == goview.ResultOK {
			if item, ok := result.Data.GetString("item"); ok {
				w.result.SetText("返回：" + item)
				return
			}
		}
		w.result.SetText("已取消")
	}, goview.WithHideParent(hideParent))
}

type ChildWindow struct {
	ctx *goview.Context
}

type IndependentWindow struct {
	ctx *goview.Context
}

func (w *IndependentWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	ctx.GetWindow().SetTitle("Independent task").SetSize(420, 280)
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(12)
	title := view.NewTextView(ctx, "独立根窗口 / 任务")
	title.SetTextSize(20).SetBold(true)
	root.AddView(title)
	closeButton := view.NewButton(ctx, "关闭当前任务")
	closeButton.OnClick(func(*view.Event) { w.ctx.Finish() })
	root.AddView(closeButton)
	ctx.SetContentView(root)
}

func (w *ChildWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(10)
	root.Padding(24)

	label := view.NewTextView(ctx, "子窗口")
	label.SetTextSize(20).SetBold(true)
	label.SetGravity(view.GravityCenter)
	root.AddView(label)

	ok := view.NewPrimaryButton(ctx, "返回 OK")
	ok.OnClick(func(*view.Event) {
		data := goview.NewIntent(nil)
		data.PutString("item", fmt.Sprintf("child %p", w))
		w.ctx.SetResult(goview.ResultOK, data)
		w.ctx.Finish()
	})
	root.AddView(ok)

	cancel := view.NewButton(ctx, "取消")
	cancel.OnClick(func(*view.Event) {
		w.ctx.SetResult(goview.ResultCanceled, nil)
		w.ctx.Finish()
	})
	root.AddView(cancel)

	ctx.SetContentView(root)
}

func main() {
	menu := goview.NewMenu(goview.MenuItem{
		Label: "File",
		Children: []goview.MenuItem{
			{
				Label:    "New Task",
				Shortcut: "Ctrl+N",
				Action: func(ctx *goview.Context) {
					ctx.StartRootWindow(goview.NewIntent(func() goview.Window { return &IndependentWindow{} }))
				},
			},
			goview.MenuSeparator(),
			{
				Label:    "Close Window",
				Shortcut: "Ctrl+Shift+W",
				Action: func(ctx *goview.Context) {
					ctx.Finish()
				},
			},
		},
	})
	err := goview.New(
		goview.WithTitle("go-view windows"),
		goview.WithSize(460, 340),
		goview.WithMenu(menu),
		goview.WithRootWindow(func() goview.Window { return &MainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
