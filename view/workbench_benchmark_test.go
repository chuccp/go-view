package view

import (
	"fmt"
	"testing"
)

type benchmarkRows struct{ count int }

func (r benchmarkRows) RowCount() int { return r.count }
func (r benchmarkRows) Cell(row, column int) TableCell {
	if column == 0 {
		return TableCell{Text: fmt.Sprint(row + 1)}
	}
	return TableCell{Text: fmt.Sprintf("row-%d-column-%d", row, column)}
}

func BenchmarkWorkbenchTable100k(b *testing.B) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 1200, 800)
	table := NewTableView(ctx)
	table.SetColumns([]TableColumn{
		{ID: "id", Title: "id", Width: 80},
		{ID: "name", Title: "name", Width: 240},
		{ID: "value", Title: "value", Width: 240},
	})
	table.SetDataSource(benchmarkRows{count: 100_000})
	root.SetContent(table)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		table.SetScrollY(float32(i % 900_000))
		root.Process()
	}
}

func BenchmarkWorkbenchTree5000(b *testing.B) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 320, 800)
	tree := NewTreeView(ctx)
	nodes := make([]TreeNode, 5000)
	for i := range nodes {
		nodes[i] = TreeNode{ID: fmt.Sprint(i), Label: fmt.Sprintf("table_%d", i)}
	}
	tree.SetNodes(nodes)
	tree.SetExpanded("root", true)
	scroll := NewScrollView(ctx)
	scroll.AddView(tree, LayoutParams{Width: MatchParent})
	root.SetContent(scroll)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scroll.ScrollTo(float32((i * 28) % 140_000))
		root.Process()
	}
}
