package main

import (
	"fmt"
	"image/png"
	"os"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/material"
	"github.com/chuccp/go-view/view"
)

type mainWindow struct {
	status *view.TextView
}

func (w *mainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(32)
	root.SetGap(20)

	title := view.NewTextView(ctx, "Material 设计与桌面交互")
	title.SetTextSize(26)
	title.SetBold(true)
	root.AddView(title)

	intro := view.NewTextView(ctx, "主题 token、组件配方与 retained View 行为相互独立。")
	intro.SetTextColor(ctx.Theme().Colors.OnSurfaceVariant)
	root.AddView(intro)

	card := material.NewCard(ctx, material.CardElevated)
	root.AddView(card, view.LayoutParams{Width: view.MatchParent})

	column := view.NewLinearLayout(ctx, view.Vertical)
	column.SetGap(16)
	card.RemoveAllViews()
	card.AddView(column)

	column.AddView(view.NewTextView(ctx, "账户设置"))

	name := material.NewTextField(ctx, "显示名称", material.TextFieldFilled)
	name.SetHint("输入你的名字")
	name.SetText("Lin")
	column.AddView(name, view.LayoutParams{Width: view.MatchParent})

	email := material.NewTextField(ctx, "邮箱", material.TextFieldOutlined)
	email.SetHint("name@example.com")
	email.SetError("请输入有效邮箱")
	email.AddLeadingIcon(svgIcon(ctx, `<path fill="none" stroke="currentColor" stroke-width="2" d="M3 5h18v14H3z M3 6l9 7 9-7"/>`))
	column.AddView(email, view.LayoutParams{Width: view.MatchParent})

	controls := view.NewLinearLayout(ctx, view.Horizontal)
	controls.SetGap(12)
	controls.AddView(view.NewTextView(ctx, "自动同步"))
	sync := material.NewSwitch(ctx, "自动同步")
	sync.SetChecked(true)
	controls.AddView(sync)
	volume := view.NewTextView(ctx, "界面尺寸")
	controls.AddView(volume)
	slider := material.NewSlider(ctx)
	slider.SetWidth(180)
	slider.SetValue(65)
	controls.AddView(slider)
	column.AddView(controls)

	numberRow := view.NewLinearLayout(ctx, view.Horizontal)
	numberRow.SetGap(12)
	numberRow.AddView(view.NewTextView(ctx, "并发数"))
	stepper := material.NewStepper(ctx)
	stepper.SetRange(1, 8, 1)
	stepper.SetValue(3)
	numberRow.AddView(stepper)
	column.AddView(numberRow)

	actions := view.NewLinearLayout(ctx, view.Horizontal)
	actions.SetGap(12)
	save := material.NewButton(ctx, "保存", material.Filled)
	preview := material.NewButton(ctx, "预览", material.Tonal)
	cancel := material.NewButton(ctx, "取消", material.Outlined)
	more := material.NewButton(ctx, "更多", material.Text)
	moreIcon := material.NewIconButton(
		ctx,
		view.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="2" fill="currentColor"/><circle cx="12" cy="12" r="2" fill="currentColor"/><circle cx="19" cy="12" r="2" fill="currentColor"/></svg>`)),
		"更多操作",
		material.Text,
	)
	save.OnClick(func(*view.Event) { w.status.SetText("设置已保存") })
	preview.OnClick(func(*view.Event) { w.status.SetText("正在预览") })
	cancel.OnClick(func(*view.Event) { w.status.SetText("已取消") })
	more.OnClick(func(*view.Event) { w.status.SetText("更多操作") })
	actions.AddView(save)
	actions.AddView(preview)
	actions.AddView(cancel)
	actions.AddView(more)
	actions.AddView(moreIcon)
	column.AddView(actions)

	outlined := material.NewCard(ctx, material.CardOutlined)
	outlined.SetPadding(16, 12, 16, 12)
	w.status = view.NewTextView(ctx, "组件保留原生按钮、输入框和键盘行为")
	w.status.SetTextColor(ctx.Theme().Colors.OnSurfaceVariant)
	outlined.AddView(w.status)
	root.AddView(outlined, view.LayoutParams{Width: view.MatchParent})

	root.SetGravity(view.GravityCenter)
	ctx.SetContentView(root)
}

func svgIcon(ctx view.Context, body string) *view.Icon {
	svg := view.MustParseSVG([]byte(`<svg viewBox="0 0 24 24">` + body + `</svg>`))
	icon := view.NewIcon(ctx, svg)
	return icon
}

func main() {
	options := []goview.Option{
		goview.WithThemes(material.Light(), material.Dark()),
		goview.WithTitle("go-view Material"),
		goview.WithSize(760, 640),
	}

	if len(os.Args) > 1 {
		density := float32(2)
		if len(os.Args) > 3 && os.Args[3] == "1x" {
			density = 1
		}
		shot := &goview.ScreenshotOptions{Density: density, MaxDimension: 1600}
		theme := material.Light()
		if len(os.Args) > 2 && os.Args[2] == "dark" {
			theme = material.Dark()
		}
		options = append(options,
			goview.WithHeadless(nil),
			goview.WithTheme(theme),
			goview.WithScreenshot(shot),
			goview.WithRootWindow(func() goview.Window { return &mainWindow{} }),
		)
		if err := goview.New(options...).Run(); err != nil {
			panic(err)
		}
		file, err := os.Create(os.Args[1])
		if err != nil {
			panic(err)
		}
		if err := png.Encode(file, shot.Image); err != nil {
			_ = file.Close()
			panic(err)
		}
		if err := file.Close(); err != nil {
			panic(err)
		}
		fmt.Printf("%s %dx%d\n", os.Args[1], shot.Image.Bounds().Dx(), shot.Image.Bounds().Dy())
		return
	}

	options = append(options, goview.WithRootWindow(func() goview.Window { return &mainWindow{} }))
	if err := goview.New(options...).Run(); err != nil {
		panic(err)
	}
}
