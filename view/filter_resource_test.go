package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func filterTestResources(t *testing.T) *Resources {
	t.Helper()
	resources, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": &fstest.MapFile{Data: []byte(`
<resources>
  <attr name="filter" format="reference"/>
  <attr name="backdropFilter" format="reference"/>
</resources>`)},
		"values/filters.xml": &fstest.MapFile{Data: []byte(`
<resources>
  <filter name="glass">
    <blur radius="6dp"/>
    <brightness amount="0.08"/>
    <grayscale amount="0.25"/>
    <hueRotate degrees="30"/>
  </filter>
  <filter name="dim">
    <brightness amount="-0.2"/>
  </filter>
</resources>`)},
		"values/styles.xml": &fstest.MapFile{Data: []byte(`
<resources>
  <style name="Widget.Glass">
    <item name="filter">@filter/glass</item>
    <item name="backdropFilter">@filter/dim</item>
  </style>
</resources>`)},
		"drawable/glass_panel.xml": &fstest.MapFile{Data: []byte(`
<surface>
  <color value="#ccffffff"/>
  <contentFilter ref="@filter/glass"/>
  <backdropFilter>
    <blur radius="12dp"/>
    <saturation amount="-0.3"/>
  </backdropFilter>
</surface>`)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(`
<FrameLayout>
  <View filter="@filter/glass" backdropFilter="@filter/dim"/>
  <View style="@style/Widget.Glass"/>
  <View surface="@surface/glass_panel"/>
</FrameLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return resources
}

func TestFilterResourcesDriveViewStyleAndSurface(t *testing.T) {
	resources := filterTestResources(t)
	ctx := &testContext{res: resources}
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(root.children) != 3 {
		t.Fatalf("inflated children = %d, want 3", len(root.children))
	}
	direct := root.children[0]
	if len(direct.contentFilters) != 4 ||
		direct.contentFilters[0].Blur != 6 ||
		direct.contentFilters[1].Brightness != 0.08 ||
		direct.contentFilters[2].Grayscale != 0.25 ||
		direct.contentFilters[3].HueRotate != 30 {
		t.Fatalf("direct filters = %#v", direct.contentFilters)
	}
	if len(direct.backdropFilters) != 1 || direct.backdropFilters[0].Brightness != -0.2 {
		t.Fatalf("direct backdrop filters = %#v", direct.backdropFilters)
	}

	styled := root.children[1]
	if len(styled.contentFilters) != 4 || styled.contentFilters[0].Blur != 6 {
		t.Fatalf("style content filters = %#v", styled.contentFilters)
	}
	if len(styled.backdropFilters) != 1 || styled.backdropFilters[0].Brightness != -0.2 {
		t.Fatalf("style backdrop filters = %#v", styled.backdropFilters)
	}

	surfaced := root.children[2]
	if len(surfaced.contentFilters) != 4 || surfaced.contentFilters[0].Blur != 6 {
		t.Fatalf("surface content filters = %#v", surfaced.contentFilters)
	}
	if len(surfaced.backdropFilters) != 2 ||
		surfaced.backdropFilters[0].Blur != 12 ||
		surfaced.backdropFilters[1].Saturation != -0.3 {
		t.Fatalf("surface backdrop filters = %#v", surfaced.backdropFilters)
	}
}

func TestViewConfigAcceptsFilterResourcesAndNullClears(t *testing.T) {
	resources := filterTestResources(t)
	ctx := &testContext{res: resources}
	view := NewView(ctx)
	if err := view.ApplyConfig(ViewConfig{Attributes: Attributes{
		"filter":         "@filter/glass",
		"backdropFilter": "@filter/dim",
	}}); err != nil {
		t.Fatal(err)
	}
	if len(view.contentFilters) != 4 || len(view.backdropFilters) != 1 {
		t.Fatalf("configured filters = content:%#v backdrop:%#v",
			view.contentFilters, view.backdropFilters)
	}
	if err := view.ApplyConfig(ViewConfig{Attributes: Attributes{
		"filter":         "@null",
		"backdropFilter": "@null",
	}}); err != nil {
		t.Fatal(err)
	}
	if len(view.contentFilters) != 0 || len(view.backdropFilters) != 0 {
		t.Fatalf("null configuration did not clear filters: content:%#v backdrop:%#v",
			view.contentFilters, view.backdropFilters)
	}
}

func TestInlineFilterAttributesParseOnceAndRoundTripDiagnostics(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(`
<FrameLayout>
  <View filter="blur:4dp;brightness:0.1;grayscale:0.25;hueRotate:30"
        backdropFilter="blur:12dp;saturation:-0.4"/>
</FrameLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	view := root.children[0]
	if len(view.contentFilters) != 4 ||
		view.contentFilters[0].Blur != 4 ||
		view.contentFilters[3].HueRotate != 30 {
		t.Fatalf("inline content filters = %#v", view.contentFilters)
	}
	if len(view.backdropFilters) != 2 ||
		view.backdropFilters[0].Blur != 12 ||
		view.backdropFilters[1].Saturation != -0.4 {
		t.Fatalf("inline backdrop filters = %#v", view.backdropFilters)
	}
	tree := TreeXML(view)
	for _, value := range []string{
		`filter="blur:4dp;brightness:0.1;grayscale:0.25;hueRotate:30"`,
		`backdropFilter="blur:12dp;saturation:-0.4"`,
	} {
		if !strings.Contains(tree, value) {
			t.Fatalf("TreeXML omitted %q:\n%s", value, tree)
		}
	}
}

func TestInvalidFilterResourcesFailAtLoadTime(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "brightness range",
			body: `<filter name="bad"><brightness amount="1.5"/></filter>`,
			want: "amount must be from -1 to 1",
		},
		{
			name: "negative blur",
			body: `<filter name="bad"><blur radius="-1dp"/></filter>`,
			want: "negative dimension",
		},
		{
			name: "unknown operation",
			body: `<filter name="bad"><noise amount="0.5"/></filter>`,
			want: "unknown filter operation",
		},
		{
			name: "missing operations",
			body: `<filter name="bad"/>`,
			want: "requires at least one operation",
		},
		{
			name: "missing style filter",
			body: `<attr name="filter" format="reference"/><style name="Bad"><item name="filter">@filter/missing</item></style>`,
			want: "missing filter",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := LoadResources(fstest.MapFS{
				"values/bad.xml": &fstest.MapFile{Data: []byte(
					"<resources>" + test.body + "</resources>",
				)},
			})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestInvalidInlineFilterFailsDuringInflate(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><View filter="blur:4;brightness:2"/></FrameLayout>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = resources.Inflate(&testContext{res: resources}, "main")
	if err == nil || !strings.Contains(err.Error(), "filter") {
		t.Fatalf("inflate error = %v, want invalid filter operation", err)
	}
}
