package view

import "testing"

func TestTabViewSelectionLayoutAndState(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 400, 300)
	tabs := NewTabView(ctx)
	first := NewTextView(ctx, "first page")
	second := NewTextView(ctx, "second page")
	third := NewTextView(ctx, "third page")
	tabs.AddTab("First", first).
		AddTab("Second", second).
		AddTab("Third", third)
	var selected int = -1
	tabs.OnTabSelected(func(index int) { selected = index })
	root.SetContent(tabs)
	root.Process()

	if tabs.SelectedIndex() != 0 || first.GetVisibility() != Visible {
		t.Fatalf("initial selection=%d first=%v", tabs.SelectedIndex(), first.GetVisibility())
	}
	if second.GetVisibility() != Invisible || third.GetVisibility() != Invisible {
		t.Fatal("inactive pages should retain layout but not draw")
	}
	if first.GetWidth() != 400 || first.GetHeight() <= 0 {
		t.Fatalf("first page size = %vx%v", first.GetWidth(), first.GetHeight())
	}
	if len(canvas.calls) == 0 {
		t.Fatal("TabView drew nothing")
	}

	tabs.tabs[1].label.PerformClick()
	if tabs.SelectedIndex() != 1 || selected != 1 {
		t.Fatalf("selection=%d callback=%d", tabs.SelectedIndex(), selected)
	}
	if first.GetVisibility() != Invisible || second.GetVisibility() != Visible {
		t.Fatal("page visibility did not follow selected tab")
	}

	tabs.onKeyDown(&Event{Key: KeyRight})
	if tabs.SelectedIndex() != 2 || selected != 2 {
		t.Fatalf("keyboard selection=%d callback=%d", tabs.SelectedIndex(), selected)
	}
	tabs.onKeyDown(&Event{Key: KeyRight})
	if tabs.SelectedIndex() != 0 {
		t.Fatalf("Right should wrap, got %d", tabs.SelectedIndex())
	}

	state := newTestState()
	tabs.SaveViewState(nil, state)
	tabs.SetSelection(1)
	tabs.RestoreViewState(nil, state)
	if tabs.SelectedIndex() != 0 {
		t.Fatalf("restored selection = %d, want 0", tabs.SelectedIndex())
	}
}

func TestTabViewRemoveKeepsValidSelection(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)
	tabs := NewTabView(ctx)
	tabs.AddTab("A", NewTextView(ctx, "a")).
		AddTab("B", NewTextView(ctx, "b")).
		AddTab("C", NewTextView(ctx, "c"))
	root.SetContent(tabs)
	root.Process()
	tabs.SelectTab(2)
	tabs.RemoveTab(2)
	if tabs.TabCount() != 2 || tabs.SelectedIndex() != 1 {
		t.Fatalf("count=%d selected=%d", tabs.TabCount(), tabs.SelectedIndex())
	}
	root.Process()
	if label, _, ok := tabs.TabAt(1); !ok || label != "B" {
		t.Fatalf("remaining tab = %q, %v", label, ok)
	}
}

func TestTabViewScrollsOverflowingTabs(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 180, 160)
	tabs := NewTabView(ctx)
	for i := 0; i < 8; i++ {
		label := "Long tab name " + string(rune('A'+i))
		tabs.AddTab(label, NewTextView(ctx, label))
	}
	root.SetContent(tabs)
	root.Process()
	maxScroll := tabs.maxTabScroll()
	if maxScroll <= 0 {
		t.Fatal("overflowing tabs did not produce scrollable width")
	}
	tabs.ScrollTabsTo(maxScroll + 100)
	if tabs.TabScrollX() != maxScroll {
		t.Fatalf("scroll = %v, want clamp %v", tabs.TabScrollX(), maxScroll)
	}
	tabs.ScrollTabsTo(0)
	tabs.SelectTab(7)
	root.Process()
	if tabs.TabScrollX() <= 0 {
		t.Fatal("selecting an off-screen tab did not reveal it")
	}
}

func TestTabViewClosableTabs(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 400, 200)
	tabs := NewTabView(ctx)
	tabs.AddTab("A", NewTextView(ctx, "a")).
		AddTab("B", NewTextView(ctx, "b")).
		AddTab("C", NewTextView(ctx, "c"))
	tabs.SetTabsClosable(true)
	root.SetContent(tabs)
	root.Process()
	if tabs.tabs[0].close.GetVisibility() != Visible {
		t.Fatal("close button is not visible")
	}
	var closed int = -1
	tabs.OnTabClose(func(index int) bool {
		closed = index
		return index != 0
	})
	tabs.tabs[0].close.PerformClick()
	if tabs.TabCount() != 3 {
		t.Fatal("vetoed close removed the tab")
	}
	tabs.tabs[1].close.PerformClick()
	if closed != 1 || tabs.TabCount() != 2 {
		t.Fatalf("closed=%d count=%d", closed, tabs.TabCount())
	}
}

func TestTabViewXMLInflate(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"values/strings.xml": `<resources>
			<string name="tabs">Tabs</string>
			<string name="first">First tab</string>
			<string name="second">Second tab</string>
		</resources>`,
		"layout/main.xml": `<TabView id="@+id/tabs" closable="true" selectedTab="1">
			<Tab title="@string/first"><TextView text="First page" /></Tab>
			<Tab title="@string/second"><LinearLayout><TextView text="Second page" /></LinearLayout></Tab>
		</TabView>`,
	})
	root, _ := newTestRoot(&testContext{}, 400, 240)
	view, err := res.Inflate(root.ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	tabs, ok := FindWidget[TabView](view, ID("tabs"))
	if !ok {
		t.Fatal("TabView not found")
	}
	if tabs.TabCount() != 2 || tabs.SelectedIndex() != 1 || !tabs.closable {
		t.Fatalf("tabs=%d selected=%d closable=%v", tabs.TabCount(), tabs.SelectedIndex(), tabs.closable)
	}
	label, page, ok := tabs.TabAt(1)
	if !ok || label != "Second tab" || page == nil {
		t.Fatalf("second tab = %q %v %v", label, page, ok)
	}
}
