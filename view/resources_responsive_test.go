package view

import (
	"testing"
	"testing/fstest"
)

type responsiveTestContext struct {
	*testContext
	width, height float32
	locale        string
}

func (c *responsiveTestContext) WindowSize() (float32, float32) {
	return c.width, c.height
}

func (c *responsiveTestContext) ResourceLocale() string {
	return c.locale
}

func resourceTextAt(
	t *testing.T,
	resources *Resources,
	ctx Context,
) string {
	t.Helper()
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	text, ok := root.FindViewById[TextView]("label")
	if !ok {
		t.Fatal("responsive label was not inflated")
	}
	return text.GetText()
}

func TestResponsiveResourcesSelectWindowLocaleAndNightVariants(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><TextView id="@+id/label" text="@string/title" /></FrameLayout>`,
		)},
		"layout-w600dp/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><TextView id="@+id/label" text="@string/title" /></FrameLayout>`,
		)},
		"layout-w600dp-h400dp/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><TextView id="@+id/label" text="large-layout" /></FrameLayout>`,
		)},
		"values/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">base</string></resources>`,
		)},
		"values-night/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">night</string></resources>`,
		)},
		"values-w600dp/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">wide</string></resources>`,
		)},
		"values-w600dp-night/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">wide-night</string></resources>`,
		)},
		"values-fr/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">bonjour</string></resources>`,
		)},
		"values-w600dp-fr/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">large-bonjour</string></resources>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}

	light := LightTheme()
	dark := LightTheme()
	dark.Dark = true
	tests := []struct {
		name   string
		width  float32
		height float32
		locale string
		theme  *Theme
		want   string
	}{
		{name: "default", width: 500, height: 300, locale: "en-US", theme: light, want: "base"},
		{name: "night", width: 500, height: 300, locale: "en-US", theme: dark, want: "night"},
		{name: "wide", width: 640, height: 300, locale: "en-US", theme: light, want: "wide"},
		{name: "wide night", width: 640, height: 300, locale: "en-US", theme: dark, want: "wide-night"},
		{name: "wide locale", width: 640, height: 300, locale: "fr-CA", theme: light, want: "large-bonjour"},
		{name: "combined layout", width: 800, height: 500, locale: "en-US", theme: light, want: "large-layout"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := &responsiveTestContext{
				testContext: &testContext{res: resources, theme: test.theme},
				width:       test.width,
				height:      test.height,
				locale:      test.locale,
			}
			if got := resourceTextAt(t, resources, ctx); got != test.want {
				t.Fatalf("responsive text = %q, want %q", got, test.want)
			}
		})
	}

	low := &responsiveTestContext{
		testContext: &testContext{res: resources, theme: light},
		width:       400,
		height:      300,
		locale:      "en-US",
	}
	if got := resourceTextAt(t, resources, low); got != "base" {
		t.Fatalf("configuration selection mutated base resources: %q", got)
	}
}

func TestResponsiveResourceQualifiersRejectInvalidDimensions(t *testing.T) {
	_, err := LoadResources(fstest.MapFS{
		"values/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">base</string></resources>`,
		)},
		"values-w0dp/strings.xml": &fstest.MapFile{Data: []byte(
			`<resources><string name="title">bad</string></resources>`,
		)},
	})
	if err == nil {
		t.Fatal("zero width qualifier was accepted")
	}
}
