package view

import (
	"testing"
	"time"
)

func paintHost(host *ViewHost, width, height float32) {
	host.Paint(&fakeCanvas{})
}

func TestDoubleClickAndContextMenu(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	button := NewButton(ctx, "target")
	var clicks, doubles, menus int
	button.OnClick(func(*Event) { clicks++ })
	button.OnDblClick(func(*Event) { doubles++ })
	button.OnContextMenu(func(*Event) { menus++ })
	host.SetContentView(button)
	paintHost(host, 200, 100)

	for i := 0; i < 2; i++ {
		host.MouseDown(20, 20, MouseLeft)
		host.MouseUp(20, 20, MouseLeft)
	}
	if clicks != 2 || doubles != 1 {
		t.Fatalf("clicks=%d doubles=%d, want 2/1", clicks, doubles)
	}

	host.MouseDown(20, 20, MouseRight)
	host.MouseUp(20, 20, MouseRight)
	if menus != 1 {
		t.Fatalf("contextmenu count = %d, want 1", menus)
	}
}

func TestLongPressSuppressesClick(t *testing.T) {
	old := longPressDelay
	longPressDelay = 10 * time.Millisecond
	defer func() { longPressDelay = old }()

	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	button := NewButton(ctx, "hold")
	var presses, clicks int
	button.OnLongPress(func(*Event) { presses++ })
	button.OnClick(func(*Event) { clicks++ })
	host.SetContentView(button)
	paintHost(host, 200, 100)

	host.MouseDown(20, 20, MouseLeft)
	time.Sleep(2 * longPressDelay)
	host.Paint(&fakeCanvas{})
	if presses != 1 {
		t.Fatalf("long press count = %d, want 1", presses)
	}
	host.MouseUp(20, 20, MouseLeft)
	if clicks != 0 {
		t.Fatalf("click fired after long press: %d", clicks)
	}
}

func TestEditTextInputEditing(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 240, 40, nil)
	edit := NewEditText(ctx, "abc")
	var inputs, changes, submits int
	edit.OnInput(func(*Event) { inputs++ })
	edit.OnChange(func(*Event) { changes++ })
	edit.OnSubmit(func(string) { submits++ })
	host.SetContentView(edit)
	if !edit.RequestFocus() {
		t.Fatal("EditText did not take focus")
	}

	host.TextInput('X')
	if got := edit.GetText(); got != "abcX" {
		t.Fatalf("text = %q, want abcX", got)
	}
	if inputs != 1 {
		t.Fatalf("input events = %d, want 1", inputs)
	}

	edit.SetSelection(1, 2)
	host.TextInput('Y')
	if got := edit.GetText(); got != "aYcX" {
		t.Fatalf("replacement text = %q, want aYcX", got)
	}
	host.KeyDown(KeyBackspace, 0, false, false, false)
	if got := edit.GetText(); got != "acX" {
		t.Fatalf("after backspace = %q, want acX", got)
	}

	host.KeyDown(KeyA, 0, false, true, false)
	host.TextInput('q')
	if got := edit.GetText(); got != "q" {
		t.Fatalf("select-all replace = %q, want q", got)
	}
	host.KeyDown(KeyEnter, 0, false, false, false)
	if submits != 1 {
		t.Fatalf("submit count = %d, want 1", submits)
	}
	if changes == 0 {
		t.Fatal("change event was not fired")
	}
	if inputs == 0 {
		t.Fatal("input events were not fired")
	}
}

func TestEditTextIMEComposition(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 240, 40, nil)
	edit := NewEditText(ctx, "ab")
	host.SetContentView(edit)
	paintHost(host, 240, 40)
	if !edit.RequestFocus() {
		t.Fatal("EditText did not take focus")
	}
	paintHost(host, 240, 40)

	var compositions int
	var composedText string
	var composedCursor int
	edit.OnComposition(func(ev *Event) {
		compositions++
		composedText, composedCursor = ev.Text, ev.Cursor
	})
	host.Composition("ni", 1)
	if !edit.IsComposing() || edit.CompositionText() != "ni" {
		t.Fatalf("composition = %v/%q", edit.IsComposing(), edit.CompositionText())
	}
	if edit.GetText() != "ab" {
		t.Fatalf("composition changed text to %q", edit.GetText())
	}
	if compositions != 1 || composedText != "ni" || composedCursor != 1 {
		t.Fatalf("composition events = %d %q/%d", compositions, composedText, composedCursor)
	}

	c := &fakeCanvas{}
	host.Paint(c)
	found := false
	for _, call := range c.calls {
		if call.op == "text" && call.text == "ni" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("composition string was not drawn")
	}
	caret, ok := host.CaretRect()
	if !ok || caret.Width() <= 0 || caret.Height() <= 0 {
		t.Fatalf("caret rect = %+v, %v", caret, ok)
	}

	host.KeyDown(KeyBackspace, 0, false, false, false)
	if edit.GetText() != "ab" {
		t.Fatal("Backspace edited base text while composing")
	}

	var inputs int
	edit.OnInput(func(*Event) { inputs++ })
	host.TextInputString("你")
	if edit.IsComposing() || edit.CompositionText() != "" {
		t.Fatal("composition was not cleared after commit")
	}
	if got := edit.GetText(); got != "ab你" {
		t.Fatalf("committed text = %q, want ab你", got)
	}
	if inputs != 1 {
		t.Fatalf("input events = %d, want 1", inputs)
	}

	host.Composition("k", 0)
	host.Composition("", 0)
	if edit.IsComposing() || edit.GetText() != "ab你" {
		t.Fatal("empty composition did not end composition cleanly")
	}

	edit.SetSelection(0, 1)
	host.Composition("x", 1)
	host.TextInputString("Z")
	if got := edit.GetText(); got != "Zb你" {
		t.Fatalf("composition over selection = %q, want Zb你", got)
	}

	edit.SetText("ab")
	edit.SetSelection(1, 1)
	host.Composition("X", 1)
	c = &fakeCanvas{}
	host.Paint(c)
	drawn := map[string]bool{}
	for _, call := range c.calls {
		if call.op == "text" {
			drawn[call.text] = true
		}
	}
	if !drawn["a"] || !drawn["X"] || !drawn["b"] {
		t.Fatalf("composition segments not drawn: %v", drawn)
	}

	edit.ClearFocus()
	if edit.IsComposing() {
		t.Fatal("blur did not clear composition")
	}
}

func TestEditTextClipboard(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 240, 40, nil)
	edit := NewEditText(ctx, "hello world")
	host.SetContentView(edit)
	if !edit.RequestFocus() {
		t.Fatal("EditText did not take focus")
	}

	edit.SetSelection(0, 5)
	host.KeyDown(KeyC, 0, false, true, false)
	if ctx.clipboard != "hello" {
		t.Fatalf("clipboard = %q, want hello", ctx.clipboard)
	}
	if edit.GetText() != "hello world" {
		t.Fatalf("copy changed text: %q", edit.GetText())
	}

	host.KeyDown(KeyX, 0, false, true, false)
	if edit.GetText() != " world" {
		t.Fatalf("after cut = %q, want %q", edit.GetText(), " world")
	}
	host.KeyDown(KeyV, 0, false, true, false)
	if edit.GetText() != "hello world" {
		t.Fatalf("after paste = %q, want hello world", edit.GetText())
	}

	ctx.clipboard = "line1\r\nline2\tend"
	ctx.clipboardSet = true
	edit.SetText("")
	if !edit.Paste() {
		t.Fatal("Paste returned false")
	}
	if got := edit.GetText(); got != "line1 line2 end" {
		t.Fatalf("sanitized paste = %q", got)
	}

	edit.SetSelection(2, 2)
	if edit.Copy() {
		t.Fatal("copy succeeded without a selection")
	}
	host.KeyDown(KeyC, 0, false, false, false)
	if edit.GetText() != "line1 line2 end" {
		t.Fatal("plain C changed the text")
	}
}

func TestScrollViewWheelAndState(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	scroll := NewScrollView(ctx)
	scroll.SetID(10)
	content := NewLinearLayout(ctx, Vertical)
	content.SetHeight(300)
	content.AddView(NewTextView(ctx, "row"))
	scroll.AddView(content)
	host.SetContentView(scroll)
	paintHost(host, 100, 100)

	host.MouseWheel(50, 50, 0, 1)
	if got := scroll.ScrollY(); got != 48 {
		t.Fatalf("scrollY = %v, want 48", got)
	}
	host.Paint(&fakeCanvas{})
	if got := content.View.bounds.Top; got != -48 {
		t.Fatalf("content top = %v, want -48", got)
	}

	scroll.ScrollBy(1000)
	if got := scroll.ScrollY(); got != 200 {
		t.Fatalf("clamped scrollY = %v, want 200", got)
	}
	paintHost(host, 100, 100)
	if got := content.View.bounds.Top; got != -200 {
		t.Fatalf("clamped content top = %v, want -200", got)
	}

	state := newTestState()
	host.SaveViewState(state)
	scroll.ScrollToTop()
	host.RestoreViewState(state)
	if got := scroll.ScrollY(); got != 200 {
		t.Fatalf("restored scrollY = %v, want 200", got)
	}
}

func TestScrollViewScrollbarOverlay(t *testing.T) {
	ctx := &testContext{}
	scroll := NewScrollView(ctx)
	child := NewView(ctx)
	child.measuredH = 400
	scroll.AddView(child)
	scroll.region.Update(Size{Width: 100, Height: 100}, Size{Height: 400})
	scroll.ScrollTo(100)

	c := &fakeCanvas{}
	scroll.DrawOverlay(scroll.View, c, Rect{Right: 100, Bottom: 100})
	var rounds []drawCall
	for _, call := range c.calls {
		if call.op == "round" {
			rounds = append(rounds, call)
		}
	}
	if len(rounds) != 2 {
		t.Fatalf("scrollbar draw calls = %d, want 2", len(rounds))
	}
	track, thumb := rounds[0], rounds[1]
	if !near(track.rect.Left, 90) || !near(track.rect.Right, 98) ||
		!near(track.rect.Top, 2) || !near(track.rect.Bottom, 98) {
		t.Fatalf("track = %+v", track.rect)
	}
	if !near(thumb.rect.Top, 26) || !near(thumb.rect.Bottom, 50) ||
		!near(thumb.rect.Left, 90) || !near(thumb.rect.Right, 98) {
		t.Fatalf("thumb = %+v", thumb.rect)
	}
	if track.paint.Color.A == 0 || thumb.paint.Color.A == 0 {
		t.Fatal("scrollbar colors are transparent")
	}

	scroll.SetScrollbarVisible(false)
	c = &fakeCanvas{}
	scroll.DrawOverlay(scroll.View, c, Rect{Right: 100, Bottom: 100})
	if len(c.calls) != 0 {
		t.Fatalf("hidden scrollbar drew %d calls", len(c.calls))
	}
}

func TestScrollViewScrollbarDrags(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 220, 120)
	scroll := NewScrollView(ctx)
	content := NewLinearLayout(ctx, Vertical)
	for index := 0; index < 20; index++ {
		content.AddView(NewTextView(ctx, "row"), LayoutParams{Width: MatchParent, Height: 30})
	}
	scroll.AddView(content, LayoutParams{Width: MatchParent})
	root.SetContent(scroll)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	host.MouseDown(214, 15, MouseLeft)
	host.MouseMove(214, 100)
	host.MouseUp(214, 100, MouseLeft)
	if scroll.ScrollY() <= 0 {
		t.Fatalf("scrollbar drag did not scroll: %f", scroll.ScrollY())
	}
	before := scroll.ScrollY()
	host.MouseMove(214, 20)
	if scroll.ScrollY() != before {
		t.Fatalf("scroll kept following after release: %f -> %f", before, scroll.ScrollY())
	}
}

type overlayOrderContent struct {
	log *[]string
}

func (o *overlayOrderContent) DrawContent(*View, Canvas, Rect) {
	*o.log = append(*o.log, "content")
}

func (o *overlayOrderContent) DrawOverlay(*View, Canvas, Rect) {
	*o.log = append(*o.log, "overlay")
}

func TestOverlayDrawerRunsAfterChildren(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	log := []string{}
	host.SetContentView(NewCustomView(ctx, &overlayOrderContent{log: &log}))
	host.Paint(&fakeCanvas{})
	want := []string{"content", "overlay"}
	if len(log) != len(want) || log[0] != want[0] || log[1] != want[1] {
		t.Fatalf("draw order = %v, want %v", log, want)
	}
}

func TestCheckBoxAndRadioGroup(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 300, 200, nil)

	check := NewCheckBox(ctx, "Remember")
	check.SetID(1)
	var changes int
	check.OnChange(func(*Event) { changes++ })
	host.SetContentView(check)
	if !check.PerformClick() {
		t.Fatal("checkbox click was not handled")
	}
	if !check.IsChecked() || changes != 1 {
		t.Fatalf("checked=%v changes=%d, want true/1", check.IsChecked(), changes)
	}
	check.SetChecked(false)
	if changes != 1 {
		t.Fatalf("programmatic SetChecked fired change: %d", changes)
	}
	check.PerformClick()
	if !check.IsChecked() || changes != 2 {
		t.Fatalf("second click checked=%v changes=%d", check.IsChecked(), changes)
	}

	group := NewRadioGroup(ctx, Vertical)
	first := NewRadioButton(ctx, "A")
	first.SetID(2)
	second := NewRadioButton(ctx, "B")
	second.SetID(3)
	group.AddView(first)
	group.AddView(second)
	var selected *RadioButton
	group.OnCheckedChange(func(r *RadioButton) { selected = r })
	host.SetContentView(group)
	paintHost(host, 300, 200)

	if !first.PerformClick() {
		t.Fatal("first radio click was not handled")
	}
	if !first.IsChecked() || second.IsChecked() || selected != first {
		t.Fatalf("after first: %v/%v selected=%v", first.IsChecked(), second.IsChecked(), selected)
	}
	if !second.PerformClick() {
		t.Fatal("second radio click was not handled")
	}
	if first.IsChecked() || !second.IsChecked() || selected != second {
		t.Fatalf("after second: %v/%v selected=%v", first.IsChecked(), second.IsChecked(), selected)
	}
	if got := group.Checked(); got != second {
		t.Fatalf("group checked = %v, want second", got)
	}
}

func TestTooltipOnHover(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	button := NewButton(ctx, "hover")
	button.SetTooltip("tip text", 10*time.Millisecond)
	host.SetContentView(button)
	paintHost(host, 200, 100)

	host.MouseMove(20, 20)
	time.Sleep(2 * defaultTooltipWait)
	host.Paint(&fakeCanvas{})
	if !host.root.tooltipVisible {
		t.Fatal("tooltip did not become visible")
	}
	canvas := &fakeCanvas{}
	host.Paint(canvas)
	found := false
	for _, call := range canvas.calls {
		if call.op == "text" && call.text == "tip text" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("tooltip text was not painted")
	}
	host.MouseDown(20, 20, MouseLeft)
	if host.root.tooltipVisible {
		t.Fatal("tooltip remained visible after mouse down")
	}
	host.MouseUp(20, 20, MouseLeft)
}

func TestM6StateRestore(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 300, 220, nil)
	build := func() (*View, *EditText, *CheckBox, *RadioGroup, *RadioButton) {
		root := NewLinearLayout(ctx, Vertical)
		edit := NewEditText(ctx, "hello")
		edit.SetID(1)
		check := NewCheckBox(ctx, "remember")
		check.SetID(2)
		group := NewRadioGroup(ctx, Vertical)
		group.SetID(3)
		first := NewRadioButton(ctx, "A")
		first.SetID(4)
		second := NewRadioButton(ctx, "B")
		second.SetID(5)
		group.AddView(first)
		group.AddView(second)
		root.AddView(edit)
		root.AddView(check)
		root.AddView(group)
		return root.View, edit, check, group, second
	}

	root, edit, check, _, second := build()
	host.SetContentView(root)
	edit.SetSelection(1, 3)
	check.SetChecked(true)
	second.SetChecked(true)
	state := newTestState()
	host.SaveViewState(state)

	root2, edit2, check2, group2, second2 := build()
	host.SetContentView(root2)
	host.RestoreViewState(state)
	if edit2.GetText() != "hello" || edit2.selStart != 1 || edit2.selEnd != 3 {
		t.Fatalf("edit state = %q %d..%d", edit2.GetText(), edit2.selStart, edit2.selEnd)
	}
	if !check2.IsChecked() {
		t.Fatal("checkbox state was not restored")
	}
	if !second2.IsChecked() || group2.Checked() != second2 {
		t.Fatal("radio group state was not restored")
	}
}

func TestResourceContextForwardsOptionalHosts(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"layout/controls.xml": `<LinearLayout orientation="vertical">` +
			`<EditText id="@+id/edit" text="abc" />` +
			`<Spinner id="@+id/spin" items="A|B" />` +
			`</LinearLayout>`,
	})
	ctx, host := newOverlayTestContext(300, 200)
	root, err := res.Inflate(ctx, "controls")
	if err != nil {
		t.Fatal(err)
	}
	host.SetContentView(root)

	edit, _ := FindWidget[EditText](root, ID("edit"))
	if edit == nil {
		t.Fatal("EditText was not inflated")
	}
	edit.SelectAll()
	if !edit.Copy() {
		t.Fatal("clipboard was not forwarded through the resource context")
	}
	if ctx.clipboard != "abc" {
		t.Fatalf("clipboard = %q, want abc", ctx.clipboard)
	}

	spinner, _ := FindWidget[Spinner](root, ID("spin"))
	if spinner == nil {
		t.Fatal("Spinner was not inflated")
	}
	if !spinner.PerformClick() {
		t.Fatal("Spinner click was not handled")
	}
	if !host.HasOverlay() {
		t.Fatal("overlay was not forwarded through the resource context")
	}
	host.DismissOverlay()
}

func TestInflateM6Widgets(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"values/strings.xml": `<resources><string name="name">Name</string></resources>`,
		"layout/form.xml": `<ScrollView id="@+id/scroll"><LinearLayout orientation="vertical" gap="8">` +
			`<EditText id="@+id/name" hint="@string/name" text="Alice" />` +
			`<CheckBox id="@+id/remember" text="Remember" checked="true" />` +
			`<RadioGroup id="@+id/group" orientation="horizontal" gap="12">` +
			`<RadioButton id="@+id/first" text="A" checked="true" />` +
			`<RadioButton id="@+id/second" text="B" />` +
			`</RadioGroup>` +
			`<Spinner id="@+id/size" items="Small|Medium|Large" selection="2" />` +
			`</LinearLayout></ScrollView>`,
	})
	ctx := &testContext{res: res}
	root, err := res.Inflate(ctx, "form")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := FindWidget[ScrollView](root, ID("scroll")); !ok {
		t.Fatal("ScrollView was not inflated")
	}
	edit, ok := FindWidget[EditText](root, ID("name"))
	if !ok || edit.GetHint() != "Name" || edit.GetText() != "Alice" {
		t.Fatalf("EditText = %+v, %v", edit, ok)
	}
	check, ok := FindWidget[CheckBox](root, ID("remember"))
	if !ok || !check.IsChecked() || check.GetText() != "Remember" {
		t.Fatalf("CheckBox = %+v, %v", check, ok)
	}
	group, ok := FindWidget[RadioGroup](root, ID("group"))
	if !ok {
		t.Fatal("RadioGroup was not inflated")
	}
	first, _ := FindWidget[RadioButton](root, ID("first"))
	second, _ := FindWidget[RadioButton](root, ID("second"))
	if first == nil || second == nil || group.Checked() != first || second.IsChecked() {
		t.Fatalf("radio state: first=%v second=%v checked=%v", first, second, group.Checked())
	}
	spinner, ok := FindWidget[Spinner](root, ID("size"))
	if !ok {
		t.Fatal("Spinner was not inflated")
	}
	if got := spinner.Items(); len(got) != 3 || got[0] != "Small" || got[1] != "Medium" || got[2] != "Large" {
		t.Fatalf("spinner items = %v", got)
	}
	if spinner.SelectedIndex() != 2 || spinner.SelectedText() != "Large" {
		t.Fatalf("spinner selection = %d/%q", spinner.SelectedIndex(), spinner.SelectedText())
	}
}
