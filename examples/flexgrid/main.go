package main

import (
	"log"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

type mainWindow struct{}

func (w *mainWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	root := view.NewFlexLayout(ctx).
		SetDirection(view.FlexColumn).
		SetGap(16)
	root.Padding(24)

	toolbar := view.NewFlexLayout(ctx).
		SetJustifyContent(view.JustifySpaceBetween).
		SetAlignItems(view.Center)
	toolbar.AddView(view.NewTextView(ctx, "Layout gallery"))
	toolbar.AddView(view.NewPrimaryButton(ctx, "Add"))
	root.AddView(toolbar, view.LayoutParams{
		Width:  view.MatchParent,
		Height: 40,
	})

	grid := view.NewGridLayout(ctx).
		SetColumns(
			view.GridFractionTrack(1),
			view.GridFractionTrack(1),
		).
		SetRows(
			view.GridAutoTrack(),
			view.GridAutoTrack(),
		).
		SetGap(12)
	for i, title := range []string{"Files", "Activity", "Storage", "Network"} {
		card := view.NewTextView(ctx, title)
		card.SetBackgroundColor(ctx.Theme().Colors.SurfaceContainer)
		card.SetRadius(12)
		card.SetPadding(16, 16, 16, 16)
		card.SetGrid(i/2+1, i%2+1, 1, 1)
		card.SetMinimumHeight(96)
		grid.AddView(card, view.LayoutParams{Width: view.MatchParent})
	}
	root.AddView(grid, view.LayoutParams{
		Width:  view.MatchParent,
		Flex:   view.FlexItemParams(1, 1, 0),
		Height: 0,
	})

	ctx.SetContentView(root)
}

func main() {
	err := goview.New(
		goview.WithTitle("Flex and Grid"),
		goview.WithSize(760, 520),
		goview.WithRootWindow(func() goview.Window { return &mainWindow{} }),
	).Run()
	if err != nil {
		log.Fatal(err)
	}
}
