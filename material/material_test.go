package material

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chuccp/go-view/view"
)

type materialTestContext struct {
	theme *view.Theme
	res   *view.Resources
}

func (c *materialTestContext) Theme() *view.Theme {
	if c.theme == nil {
		return Light()
	}
	return c.theme
}

func (c *materialTestContext) Density() float32           { return 1 }
func (c *materialTestContext) Resources() *view.Resources { return c.res }
func (c *materialTestContext) Deadline() (time.Time, bool) {
	return context.Background().Deadline()
}
func (c *materialTestContext) Done() <-chan struct{} { return context.Background().Done() }
func (c *materialTestContext) Err() error            { return context.Background().Err() }
func (c *materialTestContext) Value(key any) any     { return context.Background().Value(key) }
func (c *materialTestContext) IsUIThread() bool      { return true }

type materialFrameContext struct {
	*materialTestContext
	requests int
}

func (c *materialFrameContext) RequestFrame() bool {
	if c == nil {
		return false
	}
	c.requests++
	return true
}

type testState map[string]any

func (s testState) PutString(key, value string)        { s[key] = value }
func (s testState) PutInt(key string, value int)       { s[key] = value }
func (s testState) PutBool(key string, value bool)     { s[key] = value }
func (s testState) PutFloat(key string, value float32) { s[key] = value }
func (s testState) PutBytes(key string, value []byte)  { s[key] = append([]byte(nil), value...) }
func (s testState) GetString(key string) (string, bool) {
	value, ok := s[key].(string)
	return value, ok
}
func (s testState) GetInt(key string) (int, bool) {
	value, ok := s[key].(int)
	return value, ok
}
func (s testState) GetBool(key string) (bool, bool) {
	value, ok := s[key].(bool)
	return value, ok
}
func (s testState) GetFloat(key string) (float32, bool) {
	value, ok := s[key].(float32)
	return value, ok
}
func (s testState) GetBytes(key string) ([]byte, bool) {
	value, ok := s[key].([]byte)
	return append([]byte(nil), value...), ok
}

func TestThemesExposeMaterialTokens(t *testing.T) {
	light := Light()
	dark := Dark()
	if light.Dark || !dark.Dark {
		t.Fatal("theme dark flags are incorrect")
	}
	if light.Colors.Primary != view.Hex("#6750a4") {
		t.Fatalf("light primary = %v", light.Colors.Primary)
	}
	if dark.Colors.Primary != view.Hex("#d0bcff") {
		t.Fatalf("dark primary = %v", dark.Colors.Primary)
	}
	if light.Shapes.Full <= light.Shapes.L || light.Motion.Short <= 0 {
		t.Fatalf("shape/motion tokens are not initialized: %+v/%+v", light.Shapes, light.Motion)
	}
}

func TestSeedThemeIsDeterministicAndSupportsDarkAndReducedMotion(t *testing.T) {
	seed := view.Hex("#006c4c")
	first := FromSeed(seed, false)
	second := FromSeed(seed, false)
	dark := FromSeed(seed, true)
	if first.Colors.Primary != second.Colors.Primary || first.Colors.Surface != second.Colors.Surface {
		t.Fatal("seed theme is not deterministic")
	}
	if dark.Colors.Surface == first.Colors.Surface || dark.Colors.Primary == first.Colors.Primary {
		t.Fatal("dark seed theme did not change the palette")
	}
	SetMotionEnabled(first, false)
	if !first.Motion.Reduced {
		t.Fatal("reduced motion was not applied")
	}
}

func TestButtonVariantsAndThemeRefresh(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 300, 200, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	filled := NewButton(ctx, "Save")
	outlined := NewButton(ctx, "Cancel", Outlined)
	second := NewButton(ctx, "Second")
	root.AddView(filled)
	root.AddView(outlined)
	root.AddView(second)
	host.SetContentView(root)
	host.NotifyThemeChanged()

	if got, _ := filled.CurrentSurfaceStyle(); got.Fill != Light().Colors.Primary {
		t.Fatalf("filled background = %v", got.Fill)
	}
	if got, _ := outlined.CurrentSurfaceStyle(); got.Fill != view.Transparent ||
		got.BorderWidth != 1 || got.Border != Light().Colors.Outline {
		t.Fatalf("outlined style = %+v", got)
	}
	if got := filled.GetText(); got != "Save" {
		t.Fatalf("button text = %q", got)
	}
	if filled.CurrentStateStyleSet() != second.CurrentStateStyleSet() {
		t.Fatal("equivalent buttons do not share a state style")
	}

	ctx.theme = Dark()
	host.NotifyThemeChanged()
	if got, _ := filled.CurrentSurfaceStyle(); got.Fill != Dark().Colors.Primary {
		t.Fatalf("dark filled background = %v", got.Fill)
	}
	if got, _ := outlined.CurrentSurfaceStyle(); got.Border != Dark().Colors.Outline {
		t.Fatalf("dark outlined border = %v", got.Border)
	}
}

func TestReducedMotionDisablesButtonRippleAndTransition(t *testing.T) {
	theme := Light()
	SetMotionEnabled(theme, false)
	ctx := &materialTestContext{theme: theme}
	host := view.NewViewHost(ctx, 200, 80, nil)
	button := NewButton(ctx, "Static", Filled)
	host.SetContentView(button)
	host.NotifyThemeChanged()
	style := button.CurrentStateStyleSet()
	if style == nil || style.Transition != 0 || style.Ripple {
		t.Fatalf("reduced motion style = %+v", style)
	}
}

func TestIconButtonRetainsButtonBehavior(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 160, 100, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	icon := view.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="M4 4h16v16H4z"/></svg>`))
	button := NewIconButton(ctx, icon, "More", Filled)
	clicks := 0
	button.OnClick(func(*view.Event) { clicks++ })
	root.AddView(button)
	host.SetContentView(root)
	if !button.PerformClick() || clicks != 1 {
		t.Fatalf("icon button click=%v count=%d", button.PerformClick(), clicks)
	}
	if button.GetText() != "" || button.CurrentVisualState() == view.VisualStateDisabled {
		t.Fatal("icon button lost Button behavior")
	}
}

func TestTextFieldErrorAndCardPreserveCoreWidgets(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 300, 200, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	field := NewTextField(ctx, "Email", TextFieldOutlined)
	field.SetHint("name@example.com")
	field.SetText("alice@example.com")
	field.SetError("Invalid email")
	card := NewCard(ctx, CardOutlined)
	child := view.NewTextView(ctx, "Content")
	card.AddView(child)
	elevated := NewCard(ctx, CardElevated)
	root.AddView(field)
	root.AddView(card)
	root.AddView(elevated)
	host.SetContentView(root)
	host.NotifyThemeChanged()

	if field.Edit == nil || field.Edit.GetText() != "alice@example.com" {
		t.Fatal("TextField did not preserve EditText behavior")
	}
	if got, _ := field.Edit.CurrentSurfaceStyle(); got.Border != Light().Colors.Error {
		t.Fatalf("error border = %v", got.Border)
	}
	if field.Support.GetText() != "Invalid email" ||
		field.Support.GetVisibility() != view.Visible {
		t.Fatal("error supporting text was not shown")
	}

	if card.GetChildCount() != 1 {
		t.Fatalf("card child count = %d", card.GetChildCount())
	}
	if got, _ := card.CurrentSurfaceStyle(); got.BorderWidth != 1 {
		t.Fatalf("card outline width = %v", got.BorderWidth)
	}
	if got, _ := elevated.CurrentSurfaceStyle(); got.Elevation <= 0 {
		t.Fatal("elevated card has no elevation token")
	}
}

func TestTextFieldFloatingLabelAndIconSlots(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 360, 220, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	field := NewTextField(ctx, "Email", TextFieldOutlined)
	leading := view.NewTextView(ctx, "@")
	trailing := view.NewTextView(ctx, "!")
	field.AddLeadingIcon(leading)
	field.AddTrailingIcon(trailing)
	root.AddView(field)
	host.SetContentView(root)

	if field.Leading == nil || field.Trailing == nil {
		t.Fatal("icon slots were not installed")
	}
	if _, y := field.Label.Translation(); y <= 0 {
		t.Fatalf("empty unfocused label offset = %v, want resting position", y)
	}
	field.View.SetID(view.ID("email"))
	if !field.RequestFocus() || !field.Edit.HasFocus() {
		t.Fatal("field wrapper did not proxy focus to the editor")
	}
	if field.floatProgress != 1 {
		t.Fatalf("focused label progress = %v", field.floatProgress)
	}
	if _, y := field.Label.Translation(); y != 0 {
		t.Fatalf("floating label offset = %v", y)
	}
	field.Edit.ClearFocus()
	field.SetText("")
	if field.floatProgress != 0 {
		t.Fatalf("blurred label progress = %v", field.floatProgress)
	}
}

func TestMaterialAnimationsShareOneWindowFrame(t *testing.T) {
	ctx := &materialFrameContext{materialTestContext: &materialTestContext{theme: Light()}}
	host := view.NewViewHost(ctx, 360, 240, nil)
	clock := view.NewManualAnimationClock()
	host.SetAnimationClock(clock)
	root := view.NewLinearLayout(ctx, view.Vertical)
	field := NewTextField(ctx, "Email", TextFieldOutlined)
	toggle := NewSwitch(ctx)
	root.AddView(field)
	root.AddView(toggle)
	host.SetContentView(root)

	field.SetText("Ada")
	toggle.SetChecked(true)
	if ctx.requests != 1 {
		t.Fatalf("material animations requested %d frames, want 1", ctx.requests)
	}
	runMaterialFrame(t, host)
	clock.Advance(100 * time.Millisecond)
	runMaterialFrame(t, host)
	if field.floatProgress != 1 || field.labelAnimating {
		t.Fatalf("label progress=%v animating=%v", field.floatProgress, field.labelAnimating)
	}
	if toggle.thumbProgress == 1 || !toggle.thumbAnimating {
		t.Fatalf("thumb progress=%v animating=%v", toggle.thumbProgress, toggle.thumbAnimating)
	}
	clock.Advance(100 * time.Millisecond)
	runMaterialFrame(t, host)
	if toggle.thumbProgress != 1 || toggle.thumbAnimating {
		t.Fatalf("thumb final progress=%v animating=%v", toggle.thumbProgress, toggle.thumbAnimating)
	}
	if host.NeedsFrame() || field.IsAnimating() || toggle.IsAnimating() {
		t.Fatal("material animations did not stop after completion")
	}
}

func TestMaterialReducedMotionFinishesFloatingLabel(t *testing.T) {
	theme := Light()
	ctx := &materialFrameContext{materialTestContext: &materialTestContext{theme: theme}}
	host := view.NewViewHost(ctx, 320, 160, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	field := NewTextField(ctx, "Email", TextFieldOutlined)
	root.AddView(field)
	host.SetContentView(root)
	field.SetText("Ada")
	if !field.IsAnimating() {
		t.Fatal("floating label did not start")
	}
	theme.Motion.Reduced = true
	host.NotifyThemeChanged()
	if field.IsAnimating() || field.floatProgress != 1 || field.labelAnimating {
		t.Fatalf("reduced label: animating=%v progress=%v labelAnimating=%v",
			field.IsAnimating(), field.floatProgress, field.labelAnimating)
	}
}

func runMaterialFrame(t *testing.T, host *view.ViewHost) {
	t.Helper()
	if !host.NeedsFrame() {
		t.Fatal("material animation did not request a display frame")
	}
	host.RunFrame()
}

func TestSwitchAndSliderInteractions(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 320, 200, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	toggle := NewSwitch(ctx, "Notifications")
	slider := NewSlider(ctx)
	root.AddView(toggle)
	root.AddView(slider)
	host.SetContentView(root)

	var switches, values int
	toggle.OnCheckedChange(func(bool) { switches++ })
	slider.OnChange(func(float32) { values++ })
	if !toggle.PerformClick() || !toggle.IsChecked() || switches != 1 {
		t.Fatalf("switch click: checked=%v changes=%d", toggle.IsChecked(), switches)
	}
	slider.HandleKeyDown(slider.View, &view.Event{Key: view.KeyRight})
	if slider.Value() != 1 || values != 1 {
		t.Fatalf("slider right: value=%v changes=%d", slider.Value(), values)
	}
	slider.HandleKeyDown(slider.View, &view.Event{Key: view.KeyEnd})
	if slider.Value() != 100 {
		t.Fatalf("slider end = %v", slider.Value())
	}
	nodes := host.AccessibilityTree()
	var switchNode, sliderNode *view.AccessibilityNode
	for i := range nodes {
		switch nodes[i].Role {
		case view.AccessibilityCheckBox:
			switchNode = &nodes[i]
		case view.AccessibilityGroup:
			if nodes[i].Value == "100" {
				sliderNode = &nodes[i]
			}
		}
	}
	if switchNode == nil || !switchNode.Checked || !switchNode.Checkable {
		t.Fatal("switch accessibility state is missing")
	}
	if sliderNode == nil {
		t.Fatal("slider accessibility value is missing")
	}
}

func TestStepperBoundsAndCallbacks(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	stepper := NewStepper(ctx)
	stepper.SetRange(10, 20, 2)
	stepper.SetValue(19)
	if got := stepper.Value(); got != 20 {
		t.Fatalf("snapped value = %v, want 20", got)
	}
	var changes int
	stepper.OnChange(func(float32) { changes++ })
	stepper.Decrement()
	if stepper.Value() != 18 || changes != 1 {
		t.Fatalf("decrement value=%v changes=%d", stepper.Value(), changes)
	}
	stepper.HandleKeyDown(stepper.View, &view.Event{Key: view.KeyEnd})
	if stepper.Value() != 20 {
		t.Fatalf("stepper End key = %v", stepper.Value())
	}
	stepper.HandleKeyDown(stepper.View, &view.Event{Key: view.KeyDown})
	if stepper.Value() != 18 {
		t.Fatalf("stepper Down key = %v", stepper.Value())
	}
	if stepper.Plus == nil || stepper.Minus == nil ||
		stepper.Plus.GetText() != "+" || stepper.Minus.GetText() != "−" {
		t.Fatal("stepper controls were not created")
	}
}

func TestMaterialComponentStateRoundTrip(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	state := testState{}

	field := NewTextField(ctx, "Name")
	field.SetText("Ada").SetError("Required")
	field.SaveViewState(field.View, state)
	restoredField := NewTextField(ctx, "Name")
	restoredField.RestoreViewState(restoredField.View, state)
	if restoredField.GetText() != "Ada" || restoredField.Error() != "Required" {
		t.Fatal("text field state was not restored")
	}

	state = testState{}
	toggle := NewSwitch(ctx).SetChecked(true)
	toggle.SaveViewState(toggle.View, state)
	restoredToggle := NewSwitch(ctx)
	restoredToggle.RestoreViewState(restoredToggle.View, state)
	if !restoredToggle.IsChecked() {
		t.Fatal("switch state was not restored")
	}

	state = testState{}
	slider := NewSlider(ctx).SetValue(35)
	slider.SaveViewState(slider.View, state)
	restoredSlider := NewSlider(ctx)
	restoredSlider.RestoreViewState(restoredSlider.View, state)
	if restoredSlider.Value() != 35 {
		t.Fatal("slider state was not restored")
	}

	state = testState{}
	stepper := NewStepper(ctx).SetRange(1, 8, 1).SetValue(5)
	stepper.SaveViewState(stepper.View, state)
	restoredStepper := NewStepper(ctx).SetRange(1, 8, 1)
	restoredStepper.RestoreViewState(restoredStepper.View, state)
	if restoredStepper.Value() != 5 {
		t.Fatal("stepper state was not restored")
	}

	state = testState{}
	rail := NewNavigationRail(ctx)
	rail.SetDestinations([]NavigationDestination{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}})
	rail.SetSelected("b")
	rail.SaveViewState(rail.View, state)
	restoredRail := NewNavigationRail(ctx)
	restoredRail.SetDestinations([]NavigationDestination{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}})
	restoredRail.RestoreViewState(restoredRail.View, state)
	if restoredRail.SelectedID() != "b" {
		t.Fatal("navigation rail state was not restored")
	}
}

func TestNavigationRailListItemAndDivider(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	host := view.NewViewHost(ctx, 240, 300, nil)
	rail := NewNavigationRail(ctx)
	var selected NavigationDestination
	rail.OnSelected(func(destination NavigationDestination) { selected = destination })
	rail.SetDestinations([]NavigationDestination{
		{ID: "home", Label: "Home"},
		{ID: "settings", Label: "Settings"},
	})
	rail.SetSelected("home")
	host.SetContentView(rail)
	if !rail.buttons["settings"].PerformClick() {
		t.Fatal("rail item could not be clicked")
	}
	if rail.SelectedID() != "settings" || selected.ID != "settings" {
		t.Fatalf("rail selection=%q callback=%q", rail.SelectedID(), selected.ID)
	}

	item := NewListItem(ctx, "Title", "Supporting")
	item.SetLeading(view.NewTextView(ctx, "L"))
	item.SetTrailing(view.NewTextView(ctx, "T"))
	if item.Leading == nil || item.Trailing == nil || item.LeadingSlot.GetVisibility() != view.Visible {
		t.Fatal("list item slots were not installed")
	}
	divider := NewDivider(ctx)
	if divider.LayoutParams().Height != 1 {
		t.Fatalf("divider height = %v", divider.LayoutParams().Height)
	}
}

func TestMaterialFormValidationUsesTextFieldErrorPresenter(t *testing.T) {
	ctx := &materialTestContext{theme: Light()}
	form := NewForm(ctx)
	field := form.AddTextField(
		WithLabel("Name"),
		WithRequired(true),
	)
	if form.Submit() {
		t.Fatal("empty required field submitted")
	}
	textField, ok := field.Control().(*TextField)
	if !ok {
		t.Fatalf("form control = %T", field.Control())
	}
	if textField.Error() == "" || field.Error() != textField.Error() {
		t.Fatalf("form error=%q text field error=%q", field.Error(), textField.Error())
	}
}

func TestMaterialXMLRecipes(t *testing.T) {
	UnregisterXML()
	if err := RegisterXML(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(UnregisterXML)

	resources, err := view.LoadResources(fstest.MapFS{
		"values/attrs.xml": &fstest.MapFile{Data: []byte(
			`<resources><attr name="variant" format="string" /><attr name="size" format="string" /></resources>`,
		)},
		"values/styles.xml": &fstest.MapFile{Data: []byte(
			`<resources><style name="SaveTonalSmall"><item name="variant">tonal</item><item name="size">small</item></style></resources>`,
		)},
		"values/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="save">Save</string><string name="email">Email</string><string name="body">Body</string></resources>`,
		)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(`
<LinearLayout orientation="vertical">
    <MaterialButton id="@+id/save" text="@string/save" style="@style/SaveTonalSmall" />
    <MaterialTextField id="@+id/email" label="@string/email" variant="outlined" />
    <MaterialCard id="@+id/card" variant="filled">
        <TextView text="@string/body" />
    </MaterialCard>
    <MaterialSwitch id="@+id/notify" checked="true" label="@string/email" />
    <MaterialSlider id="@+id/amount" min="10" max="90" step="5" value="45" label="@string/body" />
    <MaterialIconButton id="@+id/more" text="+" contentDescription="@string/body" />
    <MaterialDivider id="@+id/divider" />
    <MaterialStepper id="@+id/workers" min="1" max="8" step="1" value="3" />
</LinearLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &materialTestContext{theme: Light(), res: resources}
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	host := view.NewViewHost(ctx, 480, 360, nil)
	host.SetContentView(root)
	host.NotifyThemeChanged()

	button, ok := root.FindViewByName[view.Button]("save")
	if !ok || button.GetText() != "Save" {
		t.Fatal("MaterialButton was not inflated as view.Button")
	}
	if style, _ := button.CurrentSurfaceStyle(); style.Fill != Light().Colors.SecondaryContainer {
		t.Fatalf("MaterialButton variant not applied: %+v", style)
	}
	field, ok := root.FindViewByTag[TextField]("MaterialTextField")
	if !ok || field.Label.GetText() != "Email" {
		t.Fatal("MaterialTextField was not inflated")
	}
	card, ok := root.FindViewByTag[Card]("MaterialCard")
	if !ok || card.GetChildCount() != 1 {
		t.Fatal("MaterialCard children were not inflated")
	}
	notify, ok := root.FindViewByName[Switch]("notify")
	if !ok || !notify.IsChecked() {
		t.Fatal("MaterialSwitch was not inflated")
	}
	amount, ok := root.FindViewByName[Slider]("amount")
	if !ok || amount.Value() != 45 {
		t.Fatal("MaterialSlider was not inflated")
	}
	more, ok := root.FindViewByName[view.Button]("more")
	if !ok || more.GetText() != "+" {
		t.Fatal("MaterialIconButton was not inflated")
	}
	if _, ok := root.FindViewByName[Divider]("divider"); !ok {
		t.Fatal("MaterialDivider was not inflated")
	}
	workers, ok := root.FindViewByName[Stepper]("workers")
	if !ok || workers.Value() != 3 {
		t.Fatal("MaterialStepper was not inflated")
	}
}

func TestMaterialXMLRejectsUnknownVariant(t *testing.T) {
	UnregisterXML()
	if err := RegisterXML(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(UnregisterXML)

	resources, err := view.LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<MaterialButton text="Save" variant="unknown" />`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = resources.Inflate(&materialTestContext{theme: Light()}, "main")
	if err == nil {
		t.Fatal("unknown variant was accepted")
	}
}

func TestRegisterXMLRejectsDuplicateRegistration(t *testing.T) {
	UnregisterXML()
	if err := RegisterXML(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(UnregisterXML)
	if err := RegisterXML(); err == nil {
		t.Fatal("duplicate Material XML registration was accepted")
	}
}
