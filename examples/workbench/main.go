package main

import (
	"fmt"
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/material"
	"github.com/chuccp/go-view/view"
)

type workbenchWindow struct{}

func (w *workbenchWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetBackgroundColor(ctx.Theme().Background)

	titleBar := view.NewTitleBar(ctx, "go-view workbench")
	settings := view.NewButton(ctx, "Settings")
	settings.OnClick(func(*view.Event) {
		showSettingsDialog(ctx)
	})
	titleBar.SetTrailing(settings)
	root.AddView(titleBar, view.LayoutParams{Width: view.MatchParent, Height: 40})

	tabs := view.NewTabView(ctx)
	tabs.SetTabsClosable(true)
	tabs.AddTabSpec(view.TabSpec{
		ID: "query-1", Title: "Query 1", Closable: true, Dirty: true,
	}, workbenchPage(ctx))
	tabs.AddTabSpec(view.TabSpec{
		ID: "schema", Title: "Schema", Closable: true,
	}, workbenchTree(ctx))
	root.AddView(tabs, view.LayoutParams{Width: view.MatchParent, Height: view.MatchParent, Weight: 1})
	ctx.SetContentView(root)
}

func showSettingsDialog(ctx *goview.Context) {
	var endpoint *view.EditText
	dialog := goview.SystemFormDialog(ctx,
		goview.WithTitle("Workbench settings"),
		goview.WithMessage("Update the local service endpoint."),
		goview.WithSize(520, 320),
		goview.WithSubmitText("Save"),
		goview.WithCancelText("Cancel"),
		goview.WithContent(func(ctx *goview.Context) view.ViewRef {
			form := view.NewLinearLayout(ctx, view.Vertical)
			form.SetGap(8)
			form.AddView(view.NewTextView(ctx, "Service endpoint"))
			endpoint = view.NewEditText(ctx)
			endpoint.SetText("http://127.0.0.1:8080")
			form.AddView(endpoint, view.LayoutParams{Width: view.MatchParent})
			return form
		}),
		goview.WithCollect(func(_ *goview.Context, data *goview.Bundle) bool {
			if endpoint == nil || endpoint.GetText() == "" {
				return false
			}
			data.PutString("endpoint", endpoint.GetText())
			return true
		}),
	)
	dialog.Show(func(result *goview.Result) {
		if result.Code == goview.ResultOK {
			if value, ok := result.Data.GetString("endpoint"); ok {
				ctx.GetWindow().SetTitle("go-view workbench · " + value)
			}
		}
	})
}

func workbenchPage(ctx *goview.Context) view.ViewRef {
	column := view.NewLinearLayout(ctx, view.Vertical)
	column.SetGap(8)
	column.SetPadding(10, 10, 10, 10)
	editor := view.NewCodeEditor(ctx)
	editor.SetText("SELECT id, name\nFROM users\nORDER BY id;")
	editor.SetLanguage("sql")
	editor.SetMinimumHeight(160)
	editor.SetCompletionProvider(view.CompletionFunc(func(text string, caret int) []view.CompletionItem {
		if caret == 0 {
			return nil
		}
		return []view.CompletionItem{
			{Label: "SELECT", InsertText: "SELECT ", ReplaceStart: caret, ReplaceEnd: caret},
			{Label: "FROM", InsertText: "FROM ", ReplaceStart: caret, ReplaceEnd: caret},
			{Label: "users", InsertText: "users", ReplaceStart: caret, ReplaceEnd: caret},
		}
	}))
	column.AddView(editor, view.LayoutParams{Width: view.MatchParent, Height: 180})
	table := view.NewTableView(ctx)
	table.SetColumns([]view.TableColumn{
		{ID: "id", Title: "id", Width: 70, Sortable: true},
		{ID: "name", Title: "name", Width: 220, Sortable: true},
	})
	table.SetDataSource(workbenchRows{})
	column.AddView(table, view.LayoutParams{Width: view.MatchParent, Height: view.MatchParent, Weight: 1})
	return column
}

func workbenchTree(ctx *goview.Context) view.ViewRef {
	tree := view.NewTreeView(ctx)
	nodes := []view.TreeNode{}
	for i := 1; i <= 3000; i++ {
		nodes = append(nodes, view.TreeNode{
			ID: fmt.Sprintf("table-%d", i), Label: fmt.Sprintf("table_%d", i),
			Trailing: "…", OnTrailingClick: func(view.TreeNode) {},
		})
	}
	tree.SetNodes([]view.TreeNode{{
		ID: "database", Label: "shop", HasChildren: true,
		Children: []view.TreeNode{{ID: "tables", Label: "Tables", Children: nodes}},
	}})
	tree.SetPadding(0, 0, 14, 0)
	scroll := view.NewScrollView(ctx).SetScrollbar(view.ScrollbarOptions{
		Visible: true, Interactive: true, Width: 8,
	})
	scroll.AddView(tree, view.LayoutParams{Width: view.MatchParent})
	return scroll
}

type workbenchRows struct{}

func (workbenchRows) RowCount() int { return 10000 }

func (workbenchRows) Cell(row, column int) view.TableCell {
	if column == 0 {
		return view.TableCell{Text: fmt.Sprint(row + 1)}
	}
	return view.TableCell{Text: fmt.Sprintf("User %d", row+1)}
}

func (workbenchRows) RowID(row int) string { return fmt.Sprintf("row-%d", row) }

func main() {
	err := goview.New(
		goview.WithThemes(material.Light(), material.Dark()),
		goview.WithThemeMode(goview.ThemeSystem),
		goview.WithTitle("go-view Workbench"),
		goview.WithSize(1100, 720),
		goview.WithMinSize(720, 480),
		goview.WithTitleBar(goview.TitleBarHidden),
		goview.WithRootWindow(func() goview.Window { return &workbenchWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
