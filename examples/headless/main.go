package main

import (
	"fmt"
	"image/jpeg"
	"os"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

type mainWindow struct{}

func (w *mainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.SetGap(12)
	root.Padding(24)

	title := view.NewTextView(ctx, "无头模式截图")
	title.SetTextSize(22).SetBold(true)
	title.SetGravity(view.GravityCenter)
	root.AddView(title)

	tabs := view.NewTabView(ctx)
	tabs.SetWidth(620)
	tabs.SetHeight(240)

	overview := view.NewLinearLayout(ctx, view.Vertical)
	overview.SetGravity(view.GravityCenter)
	overview.SetGap(10)
	status := view.NewTextView(ctx, "无需打开原生窗口，直接生成压缩 JPEG")
	status.SetGravity(view.GravityCenter)
	overview.AddView(status)
	overview.AddView(view.NewPrimaryButton(ctx, "Headless + pure Go"))

	details := view.NewLinearLayout(ctx, view.Vertical)
	details.SetGravity(view.GravityCenter)
	details.SetGap(10)
	details.AddView(view.NewTextView(ctx, "TabView 保留状态并支持键盘切换"))
	details.AddView(view.NewButton(ctx, "Retained mode"))

	tabs.AddTab("Overview", overview)
	tabs.AddTab("Details", details)
	root.AddView(tabs)
	ctx.SetContentView(root)
}

func main() {
	path := "headless.jpg"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	shot := &goview.ScreenshotOptions{
		MaxDimension: 1200,
	}
	err := goview.New(
		goview.WithHeadless(nil),
		goview.WithTheme(view.DarkTheme()),
		goview.WithTitle("go-view headless screenshot"),
		goview.WithSize(720, 420),
		goview.WithScreenshot(shot),
		goview.WithRootWindow(func() goview.Window { return &mainWindow{} }),
	).Run()
	if err != nil {
		panic(err)
	}
	file, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	if err := jpeg.Encode(file, shot.Image, &jpeg.Options{Quality: 82}); err != nil {
		_ = file.Close()
		panic(err)
	}
	if err := file.Close(); err != nil {
		panic(err)
	}
	fmt.Printf("%s %dx%d\n", path, shot.Image.Bounds().Dx(), shot.Image.Bounds().Dy())
}
