package view

import "testing"

func TestTreeViewNodeCallbacksAndLazyExpand(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	tree := NewTreeView(ctx).SetNodes([]TreeNode{
		{ID: "a", Label: "Alpha", Children: []TreeNode{{ID: "b", Label: "Beta"}}},
		{ID: "c", Label: "Gamma", HasChildren: true, Badge: "4"},
	})
	root.SetContent(tree)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if !fakeCanvasHasText(canvas, "Alpha") || !fakeCanvasHasText(canvas, "Gamma") {
		t.Fatalf("tree labels were not drawn: %+v", canvas.calls)
	}

	var clicked, dbl, menu TreeNode
	var expanded TreeNode
	var expandedState bool
	tree.OnNodeClick(func(n TreeNode, _ *Event) { clicked = n })
	tree.OnNodeDblClick(func(n TreeNode, _ *Event) { dbl = n })
	tree.OnNodeContextMenu(func(n TreeNode, _ *Event) { menu = n })
	tree.OnExpand(func(n TreeNode, open bool) { expanded, expandedState = n, open })

	tree.HandleMouseDown(tree.View, &Event{Button: MouseLeft, OffsetX: 80, OffsetY: 5})
	if clicked.ID != "a" {
		t.Fatalf("click = %+v", clicked)
	}
	tree.HandleDblClick(tree.View, &Event{OffsetX: 80, OffsetY: 5})
	if dbl.ID != "a" {
		t.Fatalf("double click = %+v", dbl)
	}
	tree.HandleContextMenu(tree.View, &Event{OffsetX: 80, OffsetY: 35})
	if menu.ID != "c" || tree.selected != "c" {
		t.Fatalf("context menu = %+v selected=%q", menu, tree.selected)
	}

	tree.SetExpanded("a", true)
	if expanded.ID != "a" || !expandedState {
		t.Fatalf("expand = %+v/%v", expanded, expandedState)
	}
	if !tree.IsExpanded("a") {
		t.Fatal("node is not expanded")
	}
	host.Paint(canvas)
}

func TestTreeViewUsesScrollViewForWheelAndDragging(t *testing.T) {
	ctx := &testContext{}
	nodes := make([]TreeNode, 24)
	for i := range nodes {
		nodes[i] = TreeNode{ID: string(rune('a' + i)), Label: "Table"}
	}
	tree := NewTreeView(ctx).SetNodes(nodes)
	tree.SetPadding(0, 0, 14, 0)
	selected := false
	tree.OnSelect(func(TreeNode) { selected = true })
	scroll := NewScrollView(ctx).
		SetScrollbar(ScrollbarOptions{Visible: true, Interactive: true, Width: 8})
	scroll.AddView(tree, LayoutParams{Width: MatchParent})
	root, canvas := newTestRoot(ctx, 220, 120)
	root.SetContent(scroll)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	host.MouseWheel(100, 40, 0, 1)
	if scroll.ScrollY() <= 0 {
		t.Fatal("tree wheel did not scroll its host ScrollView")
	}

	before := scroll.ScrollY()
	host.MouseDown(214, 15, MouseLeft)
	host.MouseMove(214, 100)
	host.MouseUp(214, 100, MouseLeft)
	if scroll.ScrollY() <= before {
		t.Fatalf("tree scrollbar drag did not scroll: %f -> %f", before, scroll.ScrollY())
	}
	if selected {
		t.Fatal("dragging the scrollbar selected a tree row")
	}
}

type textLayoutTestCanvas struct {
	*fakeCanvas
	layoutText []string
}

func (c *textLayoutTestCanvas) DrawTextLayout(text string, x, y float32, paint Paint) {
	c.layoutText = append(c.layoutText, text)
	c.DrawText(text, x, y, paint)
}

func TestTreeViewLabelsUseFullTextLayoutOnSceneReplay(t *testing.T) {
	ctx := &testContext{}
	canvas := &textLayoutTestCanvas{fakeCanvas: &fakeCanvas{}}
	root := newViewRoot(ctx, canvas, 260, 120)
	tree := NewTreeView(ctx).SetNodes([]TreeNode{
		{ID: "database", Label: "advertiser", HasChildren: true},
		{ID: "table", Label: "sy_action", HasChildren: true},
	})
	root.SetContent(tree)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	want := map[string]bool{"advertiser": false, "sy_action": false}
	for _, text := range canvas.layoutText {
		if _, ok := want[text]; ok {
			want[text] = true
		}
	}
	for text, found := range want {
		if !found {
			t.Fatalf("tree label %q was replayed without full text layout: %+v", text, canvas.layoutText)
		}
	}
}
