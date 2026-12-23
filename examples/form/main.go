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
var embeddedRes embed.FS

type mainWindow struct {
	ctx       *goview.Context
	name      *view.EditText
	subscribe *view.CheckBox
	priority  *view.RadioGroup
	high      *view.RadioButton
	size      *view.Spinner
	rows      *view.LinearLayout
	status    *view.TextView
	selected  string
}

func (w *mainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	w.ctx = ctx
	root := ctx.GetContentViewLayout("main")
	w.name, _ = root.FindViewByName[view.EditText]("name")
	w.subscribe, _ = root.FindViewByName[view.CheckBox]("subscribe")
	w.priority, _ = root.FindViewByName[view.RadioGroup]("priority")
	w.high, _ = root.FindViewByName[view.RadioButton]("high")
	w.size, _ = root.FindViewByName[view.Spinner]("size")
	w.rows, _ = root.FindViewByName[view.LinearLayout]("rows")
	w.status, _ = root.FindViewByName[view.TextView]("result")

	for i := 1; i <= 14; i++ {
		label := fmt.Sprintf("Row %d", i)
		row := view.NewButton(ctx, label)
		row.OnClick(func(*view.Event) {
			w.selected = label
			w.updateStatus()
		})
		w.rows.AddView(row)
	}

	w.name.OnInput(func(*view.Event) { w.updateStatus() })
	w.subscribe.OnChange(func(*view.Event) { w.updateStatus() })
	w.priority.OnCheckedChange(func(*view.RadioButton) { w.updateStatus() })
	w.size.OnSelected(func(int, string) { w.updateStatus() })
	w.updateStatus()

	if details, ok := root.FindViewByName[view.Button]("details"); ok {
		details.SetTooltip("Open a detail child window")
		details.OnClick(func(*view.Event) { w.openDetail() })
	}
	if dialog, ok := root.FindViewByName[view.Button]("dialog"); ok {
		dialog.SetTooltip("Open an in-window modal dialog")
		dialog.OnClick(func(*view.Event) { w.openDialog() })
	}
	if recreate, ok := root.FindViewByName[view.Button]("recreate"); ok {
		recreate.SetTooltip("Rebuild this Window with saved state")
		recreate.OnClick(func(*view.Event) { ctx.Recreate() })
	}
}

func (w *mainWindow) OnSaveInstanceState(out *goview.Bundle) {
	out.PutString("selected", w.selected)
}

func (w *mainWindow) OnRestoreInstanceState(saved *goview.Bundle) {
	if selected, ok := saved.GetString("selected"); ok {
		w.selected = selected
		w.updateStatus()
	}
}

func (w *mainWindow) updateStatus() {
	name := w.name.GetText()
	if name == "" {
		name = "(anonymous)"
	}
	subscribe := "no"
	if w.subscribe.IsChecked() {
		subscribe = "yes"
	}
	priority := "Low"
	if w.high != nil && w.high.IsChecked() {
		priority = "High"
	}
	selected := w.selected
	if selected == "" {
		selected = "none"
	}
	size := "Medium"
	if w.size != nil {
		size = w.size.SelectedText()
	}
	w.status.SetText(fmt.Sprintf("%s · subscribe=%s · %s · %s · row=%s", name, subscribe, priority, size, selected))
}

func (w *mainWindow) openDetail() {
	item := w.selected
	in := goview.NewIntent(func() goview.Window {
		return &detailWindow{name: w.name.GetText(), item: item}
	})
	if !w.ctx.StartWindowForResult(in, func(result *goview.Result) {
		if result.Code == goview.ResultOK {
			action, _ := result.Data.GetString("action")
			w.status.SetText("Detail returned: " + action)
			return
		}
		w.status.SetText("Detail canceled")
	}, goview.WithHideParent(true)) {
		w.status.SetText("Could not open detail window")
	}
}

func (w *mainWindow) openDialog() {
	name := w.name.GetText()
	if name == "" {
		name = "there"
	}
	content := view.NewLinearLayout(w.ctx, view.Vertical)
	content.SetGap(12)
	content.AddView(view.NewTextView(w.ctx, "Hello, "+name+"."))
	content.AddView(view.NewTextView(w.ctx, "This modal dialog blocks the form until it is dismissed."))

	buttons := view.NewLinearLayout(w.ctx, view.Horizontal)
	buttons.SetGap(8)
	dialog := view.NewDialog(w.ctx, view.WithContent(content))
	ok := view.NewPrimaryButton(w.ctx, "Confirm")
	ok.OnClick(func(*view.Event) {
		w.status.SetText("Dialog confirmed · size=" + w.size.SelectedText())
		dialog.Dismiss()
	})
	cancel := view.NewButton(w.ctx, "Cancel")
	cancel.OnClick(func(*view.Event) { dialog.Dismiss() })
	buttons.AddView(ok)
	buttons.AddView(cancel)
	content.AddView(buttons)
	if !dialog.Show() {
		w.status.SetText("Could not show the dialog")
	}
}

type detailWindow struct {
	name string
	item string
}

func (w *detailWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	ctx.GetWindow().SetTitle("Detail").SetSize(380, 260)

	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(20)
	root.SetGap(12)
	root.AddView(view.NewTextView(ctx, "Name: "+w.name))
	item := w.item
	if item == "" {
		item = "(no row selected)"
	}
	root.AddView(view.NewTextView(ctx, "Row: "+item))

	buttons := view.NewLinearLayout(ctx, view.Horizontal)
	buttons.SetGap(8)
	ok := view.NewPrimaryButton(ctx, "OK")
	ok.OnClick(func(*view.Event) {
		ctx.SetResult(goview.ResultOK, goview.NewIntent(nil).PutString("action", "details-ok"))
		ctx.Finish()
	})
	cancel := view.NewButton(ctx, "Cancel")
	cancel.OnClick(func(*view.Event) {
		ctx.SetResult(goview.ResultCanceled, nil)
		ctx.Finish()
	})
	buttons.AddView(ok)
	buttons.AddView(cancel)
	root.AddView(buttons)
	ctx.SetContentView(root)
}

func main() {
	res, err := fs.Sub(embeddedRes, "res")
	if err != nil {
		log.Fatal(err)
	}
	err = goview.New(
		goview.WithTitle("go-view form"),
		goview.WithSize(540, 640),
		goview.WithResourceFS(res),
		goview.WithRootWindow(func() goview.Window { return &mainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
