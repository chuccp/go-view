package view

import "testing"

func TestAccessibilityTreeAndActions(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 320, 220)
	content := NewLinearLayout(ctx, Vertical)
	title := NewTextView(ctx, "Visible title")
	title.SetContentDescription("Screen title")
	button := NewButton(ctx, "Save")
	clicks := 0
	button.OnClick(func(*Event) { clicks++ })
	check := NewCheckBox(ctx, "Remember me")
	check.SetChecked(true)
	hidden := NewButton(ctx, "Hidden")
	hidden.SetVisibility(Gone)
	decorative := NewTextView(ctx, "decoration")
	decorative.SetAccessible(false)
	edit := NewEditText(ctx, "")
	edit.SetHint("Name")
	content.AddView(title)
	content.AddView(button)
	content.AddView(check)
	content.AddView(hidden)
	content.AddView(decorative)
	content.AddView(edit)
	root.SetContent(content)
	root.Process()

	host := &ViewHost{root: root}
	nodes := host.AccessibilityTree()
	if len(nodes) != 4 {
		t.Fatalf("accessibility nodes = %d, want 4: %+v", len(nodes), nodes)
	}
	byRole := make(map[AccessibilityRole]AccessibilityNode)
	for _, node := range nodes {
		byRole[node.Role] = node
	}
	if got := byRole[AccessibilityStaticText].Label; got != "Screen title" {
		t.Fatalf("text label = %q", got)
	}
	buttonNode, ok := byRole[AccessibilityButton]
	if !ok || buttonNode.Label != "Save" || !buttonNode.PressAction {
		t.Fatalf("button node = %+v", buttonNode)
	}
	checkNode := byRole[AccessibilityCheckBox]
	if !checkNode.Checkable || !checkNode.Checked {
		t.Fatalf("checkbox node = %+v", checkNode)
	}
	if editNode := byRole[AccessibilityTextField]; editNode.Label != "Name" {
		t.Fatalf("text field node = %+v", editNode)
	}

	if !host.PerformAccessibilityAction(buttonNode.ID, "press") || clicks != 1 {
		t.Fatalf("press action clicks=%d", clicks)
	}
	editNode := byRole[AccessibilityTextField]
	if !host.PerformAccessibilityAction(editNode.ID, "focus") || !edit.HasFocus() {
		t.Fatal("focus action did not focus the text field")
	}
}

type customAccessible struct {
	*View
}

func (c *customAccessible) AccessibilityInfo(*View) AccessibilityInfo {
	return AccessibilityInfo{
		Role:  AccessibilityImage,
		Label: "Custom visual",
		Help:  "custom help",
	}
}

func TestCustomAccessibilityProvider(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	content := &customAccessible{View: NewView(ctx)}
	content.content = content
	root.SetContent(content)
	root.Process()
	host := &ViewHost{root: root}
	nodes := host.AccessibilityTree()
	if len(nodes) != 1 || nodes[0].Role != AccessibilityImage ||
		nodes[0].Label != "Custom visual" || nodes[0].Help != "custom help" {
		t.Fatalf("custom nodes = %+v", nodes)
	}
}

func TestAccessibilityLiveRegionAnnouncesTextChanges(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 120)
	status := NewTextView(ctx, "idle")
	status.SetAccessibilityLiveRegion(AccessibilityLiveAssertive)
	root.SetContent(status)
	root.Process()

	status.SetText("saved")
	root.Process()
	if ctx.announcement != "saved" || ctx.announcePriority != AccessibilityAnnouncementAssertive {
		t.Fatalf("announcement=%q priority=%v", ctx.announcement, ctx.announcePriority)
	}
}
