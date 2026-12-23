package view

import (
	"fmt"
	"testing"
	"time"
)

func TestSearchAndCalendar(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 320)
	search := NewSearchField(ctx).OnSearch(func(query string) {
		if query != "" {
			t.Fatalf("search query = %q", query)
		}
	})
	search.SetText("hello")
	root.SetContent(search)
	root.Process()
	search.HandleKeyDown(search.View, &Event{Key: KeyEscape})
	if search.GetText() != "" {
		t.Fatalf("Escape did not clear search: %q", search.GetText())
	}

	calendar := NewCalendar(ctx).SetSelected(time.Date(2024, 2, 15, 0, 0, 0, 0, time.Local))
	root.SetContent(calendar)
	root.Process()
	calendar.HandleKeyDown(calendar.View, &Event{Key: KeyRight})
	if got := calendar.Selected().Day(); got != 16 {
		t.Fatalf("calendar selected day = %d", got)
	}
	calendar.DrawContent(calendar.View, canvas, Rect{Right: 238, Bottom: 238})
}

func TestTreeViewExpansionAndSelection(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 280, 180)
	tree := NewTreeView(ctx).SetNodes([]TreeNode{
		{ID: "src", Label: "src", Children: []TreeNode{
			{ID: "main", Label: "main.go"},
			{ID: "util", Label: "util.go"},
		}},
		{ID: "readme", Label: "README.md"},
	})
	root.SetContent(tree)
	root.Process()
	if len(tree.entries) != 2 {
		t.Fatalf("collapsed entries = %d", len(tree.entries))
	}
	tree.HandleKeyDown(tree.View, &Event{Key: KeyRight})
	if len(tree.entries) != 4 || !tree.expanded["src"] {
		t.Fatalf("expanded entries = %d", len(tree.entries))
	}
	tree.HandleKeyDown(tree.View, &Event{Key: KeyDown})
	if node, ok := tree.Selected(); !ok || node.ID != "main" {
		t.Fatalf("selected node = %+v, %v", node, ok)
	}
	root.Process()
	tree.DrawContent(tree.View, canvas, Rect{Right: 280, Bottom: 180})
}

func TestAvatarAndChartDraw(t *testing.T) {
	ctx := &testContext{}
	avatar := NewAvatar(ctx, "Ada Lovelace")
	if got := avatarInitials(avatar.name); got != "AD" {
		t.Fatalf("initials = %q", got)
	}
	canvas := &fakeCanvas{}
	avatar.DrawContent(avatar.View, canvas, Rect{Right: 40, Bottom: 40})
	if len(canvas.calls) == 0 {
		t.Fatal("avatar drew nothing")
	}

	chart := NewChart(ctx).
		SetLabels("A", "B", "C").
		SetSeries(
			ChartSeries{Name: "one", Values: []float32{2, 4, 3}},
			ChartSeries{Name: "two", Color: RGB(220, 38, 38), Values: []float32{1, 3, 5}},
		)
	canvas = &fakeCanvas{}
	chart.DrawContent(chart.View, canvas, Rect{Right: 300, Bottom: 180})
	if len(canvas.calls) < 10 {
		t.Fatalf("chart draw calls = %d", len(canvas.calls))
	}
}

type gridTestAdapter struct {
	count   int
	created int
	reused  int
}

func (a *gridTestAdapter) Count() int { return a.count }
func (a *gridTestAdapter) BindView(
	ctx Context,
	position int,
	convert ViewRef,
) ViewRef {
	view, _ := convert.(*TextView)
	if view == nil {
		view = NewTextView(ctx)
		a.created++
	} else {
		a.reused++
	}
	view.SetText(fmt.Sprintf("cell %d", position))
	return view
}

func TestGridViewVirtualizationAndReuse(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	adapter := &gridTestAdapter{count: 10000}
	grid := NewGridView(ctx).
		SetCellSize(80, 60).
		SetGap(8).
		SetAdapter(adapter)
	root.SetContent(grid)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if grid.GetChildCount() == 0 || grid.GetChildCount() > 18 {
		t.Fatalf("attached grid cells = %d", grid.GetChildCount())
	}
	grid.ScrollToPosition(5000)
	host.Paint(canvas)
	cell, ok := grid.GetChildAtPosition(5000).(*TextView)
	if !ok || cell.GetText() != "cell 5000" {
		t.Fatalf("cell 5000 = %#v", grid.GetChildAtPosition(5000))
	}
	if adapter.reused == 0 {
		t.Fatal("grid cells were not recycled")
	}
}
