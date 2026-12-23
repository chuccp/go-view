package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func configTestResources(t *testing.T) *Resources {
	t.Helper()
	res, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources>
			<attr name="background" format="color|reference" />
			<attr name="textColor" format="color|reference" />
			<attr name="minHeight" format="dimension|reference" />
			<attr name="padding" format="dimension|reference" />
			<attr name="radius" format="dimension|reference" />
			<attr name="borderWidth" format="dimension|reference" />
			<attr name="borderColor" format="color|reference" />
			<attr name="text" format="string|reference" />
			<attr name="textAppearance" format="reference" />
			<attr name="textSize" format="dimension|reference" />
			<attr name="onClick" format="string" />
			<attr name="buttonStyle" format="reference" />
		</resources>`)},
		"values/strings.xml": {Data: []byte(`<resources>
			<string name="save">Save</string>
		</resources>`)},
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="Theme.App">
				<item name="buttonStyle">@style/Widget.App.Button</item>
			</style>
			<style name="TextAppearance.App.Button">
				<item name="textSize">16sp</item>
			</style>
			<style name="Widget.Base.Button">
				<item name="minHeight">34dp</item>
				<item name="padding">12dp</item>
				<item name="radius">?attr/shapeCornerSmall</item>
			</style>
			<style name="Widget.App.Button" parent="Widget.Base.Button">
				<item name="background">?attr/colorSurfaceContainer</item>
				<item name="textColor">@color/button_text</item>
				<item name="textAppearance">@style/TextAppearance.App.Button</item>
				<item name="borderWidth">1dp</item>
				<item name="borderColor">?attr/colorOutlineVariant</item>
			</style>
		</resources>`)},
		"color/button_text.xml": {Data: []byte(`<selector xmlns:view="urn:go-view">
			<item view:state_enabled="false" view:color="#778899" />
			<item view:state_pressed="true" view:color="#112233" />
			<item view:state_invalid="true" view:color="#AA0000" />
			<item view:color="?attr/colorOnSurface" />
		</selector>`)},
		"layout/main.xml": {Data: []byte(`<Button
			xmlns:view="urn:go-view"
			view:id="@+id/action"
			style="@style/Widget.App.Button"
			view:text="@string/save"
			view:textSize="20sp"
			view:onClick="saveDocument"
			view:layout_width="120dp"
			view:layout_height="wrap_content" />`)},
		"layout/default.xml": {Data: []byte(`<Button
			xmlns:view="urn:go-view"
			view:id="@+id/default_action"
			view:text="@string/save" />`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestInflateStyleThemeAndAction(t *testing.T) {
	res := configTestResources(t)
	ctx := &testContext{res: res}
	clicked := 0
	if err := ctx.BindViewAction("saveDocument", func(_ Context, _ *Event) {
		clicked++
	}); err != nil {
		t.Fatal(err)
	}
	tree, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	button, ok := FindWidget[Button](tree, ID("action"))
	if !ok {
		t.Fatal("styled Button not found")
	}
	root, canvas := newTestRoot(ctx, 300, 200)
	root.SetContent(tree)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if button.GetText() != "Save" || button.minHeight != 34 {
		t.Fatalf("button text/minHeight = %q/%v", button.GetText(), button.minHeight)
	}
	if button.resolvedFontSize() != 20 {
		t.Fatalf("text appearance size = %v", button.resolvedFontSize())
	}
	if button.LayoutParams().Width != 120 || button.LayoutParams().Height != WrapContent {
		t.Fatalf("layout params = %+v", button.LayoutParams())
	}
	styleSet := button.CurrentStateStyleSet()
	if styleSet == nil {
		t.Fatal("style did not produce a state style")
	}
	if styleSet.Normal.Text != ctx.Theme().Colors.OnSurface || styleSet.Pressed.Text != RGB(0x11, 0x22, 0x33) {
		t.Fatalf("state colors = normal %+v pressed %+v", styleSet.Normal.Text, styleSet.Pressed.Text)
	}

	if !button.PerformClick() || clicked != 1 {
		t.Fatalf("action clicks = %d, want 1", clicked)
	}
	ctx.theme = DarkTheme()
	host.NotifyThemeChanged()
	host.Paint(canvas)
	if got := button.CurrentStateStyleSet().Normal.Text; got != ctx.Theme().Colors.OnSurface {
		t.Fatalf("theme-dependent selector text = %+v, want %+v", got, ctx.Theme().Colors.OnSurface)
	}
	button.SetInvalid(true)
	host.Paint(canvas)
	if style, ok := button.CurrentSurfaceStyle(); !ok || style.Text != RGB(0xAA, 0, 0) {
		t.Fatalf("invalid selector style = %+v, %v", style, ok)
	}
}

func TestApplyConfigUsesSameStyleChain(t *testing.T) {
	res := configTestResources(t)
	ctx := &testContext{res: res}
	clicked := 0
	if err := ctx.BindViewAction("saveDocument", func(_ Context, _ *Event) {
		clicked++
	}); err != nil {
		t.Fatal(err)
	}
	button := NewButton(ctx, "Save")
	err := button.ApplyConfig(ViewConfig{
		Style: "@style/Widget.App.Button",
		Layout: LayoutConfig{
			Width: 140, Height: 40,
		},
		Attributes: Attributes{"text": "Configured"},
		Events:     EventConfig{Click: Action("saveDocument")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if button.GetText() != "Configured" {
		t.Fatalf("configured button text = %q", button.GetText())
	}
	if button.LayoutParams().Width != 140 || button.LayoutParams().Height != 40 {
		t.Fatalf("layout = %+v", button.LayoutParams())
	}
	root, canvas := newTestRoot(ctx, 300, 200)
	root.SetContent(button)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if button.CurrentStateStyleSet() == nil {
		t.Fatal("ApplyConfig did not resolve selector style")
	}
	if !button.PerformClick() || clicked != 1 {
		t.Fatalf("ApplyConfig action clicks = %d, want 1", clicked)
	}
	if err := button.ApplyConfig(ViewConfig{Attributes: Attributes{"layout_width": "10dp"}}); err == nil ||
		!strings.Contains(err.Error(), "ViewConfig.Layout") {
		t.Fatalf("layout attribute error = %v", err)
	}
	if err := button.ApplyConfig(ViewConfig{Attributes: Attributes{"onClick": "save"}}); err == nil ||
		!strings.Contains(err.Error(), "ViewConfig.Events") {
		t.Fatalf("event attribute error = %v", err)
	}
}

func TestThemeDefStyleAttr(t *testing.T) {
	res := configTestResources(t)
	ctx := &testContext{res: res, themeStyle: "Theme.App"}
	tree, err := res.Inflate(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	button, ok := FindWidget[Button](tree, ID("default_action"))
	if !ok {
		t.Fatal("default styled Button not found")
	}
	if button.minHeight != 34 || button.radius != 8 {
		t.Fatalf("default style minHeight/radius = %v/%v", button.minHeight, button.radius)
	}

	configured := NewButton(ctx, "Save")
	if err := configured.ApplyConfig(ViewConfig{}); err != nil {
		t.Fatal(err)
	}
	if configured.minHeight != 34 || configured.radius != 8 {
		t.Fatalf("ApplyConfig default style minHeight/radius = %v/%v", configured.minHeight, configured.radius)
	}
}

func TestValuesNightOverridesBaseResources(t *testing.T) {
	res, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources>
			<attr name="background" format="color|reference" />
			<attr name="buttonStyle" format="reference" />
		</resources>`)},
		"values/colors.xml":       {Data: []byte(`<resources><color name="panel">#FFFFFF</color></resources>`)},
		"values-night/colors.xml": {Data: []byte(`<resources><color name="panel">#000000</color></resources>`)},
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="Theme.App"><item name="buttonStyle">@style/Widget.NightButton</item></style>
			<style name="Widget.NightButton"><item name="background">@color/panel</item></style>
		</resources>`)},
		"layout/main.xml": {Data: []byte(`<Button xmlns:view="urn:go-view"
			view:id="@+id/action" view:text="Action" />`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &testContext{res: res, theme: LightTheme(), themeStyle: "Theme.App"}
	lightTree, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	lightButton, _ := FindWidget[Button](lightTree, ID("action"))
	if lightButton.bg != Hex("#FFFFFF") {
		t.Fatalf("light resource color = %+v", lightButton.bg)
	}
	ctx.theme = DarkTheme()
	darkTree, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	darkButton, _ := FindWidget[Button](darkTree, ID("action"))
	if darkButton.bg != Hex("#000000") {
		t.Fatalf("night resource color = %+v", darkButton.bg)
	}
}

func TestAttributeFormatRejectsWrongLiteral(t *testing.T) {
	_, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources>
			<attr name="background" format="color|reference" />
		</resources>`)},
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="Bad"><item name="background">12dp</item></style>
		</resources>`)},
	})
	if err == nil || !strings.Contains(err.Error(), "does not match declared format") {
		t.Fatalf("format error = %v", err)
	}
}

func TestThemeChangeReappliesDynamicResourcesWithoutRebuild(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources>
			<attr name="background" format="color|reference" />
		</resources>`)},
		"values/colors.xml": {Data: []byte(`<resources>
			<color name="surface">#FFFFFF</color>
		</resources>`)},
		"values-night/colors.xml": {Data: []byte(`<resources>
			<color name="surface">#000000</color>
		</resources>`)},
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="Widget.Surface"><item name="background">@color/surface</item></style>
		</resources>`)},
		"layout/main.xml": {Data: []byte(`<View xmlns:view="urn:go-view" style="@style/Widget.Surface" />`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	theme := LightTheme()
	ctx := &testContext{res: resources, theme: theme}
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	host := NewViewHost(ctx, 80, 40, nil)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	if root.bg != Hex("#FFFFFF") {
		t.Fatalf("light background = %v", root.bg)
	}
	dark := DarkTheme()
	ctx.theme = dark
	host.NotifyThemeChanged()
	host.Paint(&fakeCanvas{})
	if root.bg != Hex("#000000") {
		t.Fatalf("dark background = %v", root.bg)
	}
}

func TestStyleErrors(t *testing.T) {
	_, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources><attr name="background" format="color|reference" /></resources>`)},
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="A" parent="B"><item name="background">#fff</item></style>
			<style name="B" parent="A"><item name="background">#000</item></style>
		</resources>`)},
	})
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle error = %v", err)
	}
	_, err = LoadResources(fstest.MapFS{
		"values/styles.xml": {Data: []byte(`<resources>
			<style name="Bad"><item name="background">#fff</item></style>
		</resources>`)},
	})
	if err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("undeclared attr error = %v", err)
	}
}
