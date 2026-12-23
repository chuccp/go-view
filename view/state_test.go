package view

import "testing"

type testState struct {
	values map[string]any
}

func newTestState() *testState {
	return &testState{values: make(map[string]any)}
}

func (s *testState) PutString(key, value string)        { s.values[key] = value }
func (s *testState) PutInt(key string, value int)       { s.values[key] = value }
func (s *testState) PutBool(key string, value bool)     { s.values[key] = value }
func (s *testState) PutFloat(key string, value float32) { s.values[key] = value }
func (s *testState) PutBytes(key string, value []byte) {
	cp := make([]byte, len(value))
	copy(cp, value)
	s.values[key] = cp
}

func (s *testState) GetString(key string) (string, bool) {
	v, ok := s.values[key]
	if !ok {
		return "", false
	}
	out, ok := v.(string)
	return out, ok
}
func (s *testState) GetInt(key string) (int, bool) {
	v, ok := s.values[key]
	if !ok {
		return 0, false
	}
	out, ok := v.(int)
	return out, ok
}
func (s *testState) GetBool(key string) (bool, bool) {
	v, ok := s.values[key]
	if !ok {
		return false, false
	}
	out, ok := v.(bool)
	return out, ok
}
func (s *testState) GetFloat(key string) (float32, bool) {
	v, ok := s.values[key]
	if !ok {
		return 0, false
	}
	out, ok := v.(float32)
	return out, ok
}
func (s *testState) GetBytes(key string) ([]byte, bool) {
	v, ok := s.values[key]
	if !ok {
		return nil, false
	}
	out, ok := v.([]byte)
	if !ok {
		return nil, false
	}
	cp := make([]byte, len(out))
	copy(cp, out)
	return cp, true
}

type customStateful struct {
	value string
}

func (c *customStateful) SaveViewState(_ *View, state StateWriter) {
	state.PutString("value", c.value)
}

func (c *customStateful) RestoreViewState(_ *View, state StateReader) {
	if value, ok := state.GetString("value"); ok {
		c.value = value
	}
}

func TestViewStateSaveRestore(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 300, 200, nil)
	root := NewLinearLayout(ctx, Vertical)

	title := NewTextView(ctx, "title")
	title.SetID(ID("title"))
	button := NewButton(ctx, "press")
	button.SetID(ID("button"))
	custom := &customStateful{value: "custom"}
	customView := NewCustomView(ctx, custom)
	customView.SetID(ID("custom"))

	root.AddView(title)
	root.AddView(button)
	root.AddView(customView)
	host.SetContentView(root)
	if !button.RequestFocus() {
		t.Fatal("button could not take focus")
	}
	host.root.setFocus(button.View, true)

	state := newTestState()
	host.SaveViewState(state)

	title.SetText("changed")
	button.SetText("changed")
	custom.value = "changed"
	button.ClearFocus()

	host.RestoreViewState(state)
	if got := title.GetText(); got != "title" {
		t.Fatalf("title = %q, want title", got)
	}
	if got := button.GetText(); got != "press" {
		t.Fatalf("button = %q, want press", got)
	}
	if got := custom.value; got != "custom" {
		t.Fatalf("custom = %q, want custom", got)
	}
	if !button.HasFocus() {
		t.Fatal("focus was not restored by ID")
	}
	if !button.IsFocusVisible() {
		t.Fatal("keyboard focus visibility was not restored")
	}
}

func TestViewStatePerID(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 300, 200, nil)
	root := NewLinearLayout(ctx, Vertical)
	first := NewTextView(ctx, "one")
	first.SetID(1)
	second := NewTextView(ctx, "two")
	second.SetID(2)
	root.AddView(first)
	root.AddView(second)
	host.SetContentView(root)

	state := newTestState()
	host.SaveViewState(state)
	first.SetText("x")
	second.SetText("y")
	host.RestoreViewState(state)

	if first.GetText() != "one" || second.GetText() != "two" {
		t.Fatalf("restored texts = %q, %q", first.GetText(), second.GetText())
	}
}

type customThemeHandler struct {
	calls int
	theme *Theme
}

func (c *customThemeHandler) OnThemeChanged(_ *View, theme *Theme) {
	c.calls++
	c.theme = theme
}

func TestThemeSwitchUpdatesBuiltins(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 300, 200, nil)
	root := NewLinearLayout(ctx, Vertical)
	primary := NewPrimaryButton(ctx, "primary")
	primary.SetID(1)
	secondary := NewButton(ctx, "secondary")
	secondary.SetID(2)
	custom := &customThemeHandler{}
	customView := NewCustomView(ctx, custom)
	customView.SetID(3)
	root.AddView(primary)
	root.AddView(secondary)
	root.AddView(customView)
	host.SetContentView(root)

	light := LightTheme()
	if primary.faces[0] != light.Accent {
		t.Fatalf("primary face = %v, want light accent", primary.faces[0])
	}
	if secondary.faces[0] != light.Surface || secondary.borderColor != light.Border {
		t.Fatalf("secondary style = %v/%v, want light surface/border", secondary.faces[0], secondary.borderColor)
	}

	dark := DarkTheme()
	ctx.theme = dark
	host.NotifyThemeChanged()

	if primary.faces[0] != dark.Accent || primary.resolvedTextColor() != dark.AccentText {
		t.Fatalf("primary after theme = %v/%v, want dark accent/accent text", primary.faces[0], primary.resolvedTextColor())
	}
	if secondary.faces[0] != dark.Surface || secondary.borderColor != dark.Border {
		t.Fatalf("secondary after theme = %v/%v, want dark surface/border", secondary.faces[0], secondary.borderColor)
	}
	if secondary.resolvedTextColor() != dark.Text {
		t.Fatalf("secondary text = %v, want dark text", secondary.resolvedTextColor())
	}
	if custom.calls != 1 || custom.theme != dark {
		t.Fatalf("custom theme handler calls=%d theme=%p, want dark", custom.calls, custom.theme)
	}
}

func TestThemeSwitchPreservesExplicitOverrides(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 300, 200, nil)
	button := NewButton(ctx, "custom")
	host.SetContentView(button)

	customBg := Hex("#123456")
	customBorder := Hex("#654321")
	customText := Hex("#abcdef")
	button.SetBackgroundColor(customBg)
	button.SetBorder(2, customBorder)
	button.SetRadius(3)
	button.SetTextColor(customText)

	ctx.theme = DarkTheme()
	host.NotifyThemeChanged()

	if button.hasFaces || button.backgroundForState() != customBg {
		t.Fatalf("background override lost: faces=%v bg=%v", button.hasFaces, button.backgroundForState())
	}
	if button.borderWidth != 2 || button.borderColor != customBorder {
		t.Fatalf("border override lost: %v/%v", button.borderWidth, button.borderColor)
	}
	if button.radius != 3 {
		t.Fatalf("radius override lost: %v", button.radius)
	}
	if button.resolvedTextColor() != customText {
		t.Fatalf("text color override lost: %v", button.resolvedTextColor())
	}
}
