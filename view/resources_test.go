package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func loadTestResources(t *testing.T, files map[string]string) *Resources {
	t.Helper()
	mfs := fstest.MapFS{}
	for name, data := range files {
		mfs[name] = &fstest.MapFile{Data: []byte(data)}
	}
	res, err := LoadResources(mfs)
	if err != nil {
		t.Fatalf("LoadResources: %v", err)
	}
	return res
}

func TestLoadResourcesValues(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"values/strings.xml": `<resources><string name="title">Hello &amp; Bye</string></resources>`,
		"values/colors.xml":  `<resources><color name="primary">#80112233</color></resources>`,
		"values/dimens.xml":  `<resources><dimen name="gap">12dp</dimen></resources>`,
		"layout/main.xml":    `<View />`,
	})

	if got, ok := res.String("title"); !ok || got != "Hello & Bye" {
		t.Fatalf("string = %q, %v", got, ok)
	}
	c, ok := res.Color("primary")
	if !ok || c.A != 0x80 || c.R != 0x11 || c.G != 0x22 || c.B != 0x33 {
		t.Fatalf("color = %+v, %v", c, ok)
	}
	if d, ok := res.Dimen("gap"); !ok || !near(d, 12) {
		t.Fatalf("dimen = %v, %v", d, ok)
	}
	if names := res.LayoutNames(); len(names) != 1 || names[0] != "main" {
		t.Fatalf("layouts = %v", names)
	}
}

func TestInflateLayout(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"values/strings.xml": `<resources>
			<string name="title">Counter</string>
			<string name="action">Add</string>
		</resources>`,
		"values/colors.xml": `<resources><color name="primary">#80112233</color></resources>`,
		"values/dimens.xml": `<resources><dimen name="gap">12dp</dimen></resources>`,
		"layout/main.xml": `<LinearLayout orientation="vertical" gap="@dimen/gap"
			gravity="center" padding="10dp 8dp">
			<TextView id="@+id/title" text="@string/title" textSize="20dp" bold="true"
				textColor="@color/primary" gravity="center" />
			<Button id="@+id/action" text="@string/action" minWidth="120" />
		</LinearLayout>`,
	})

	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	view, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatalf("Inflate: %v", err)
	}
	col := view.content.(*LinearLayout)
	if col.orientation != Vertical {
		t.Fatalf("orientation = %v", col.orientation)
	}
	if !near(col.gap, 12) {
		t.Fatalf("gap = %v", col.gap)
	}
	if !near(col.padding.Left, 8) || !near(col.padding.Top, 10) || !near(col.padding.Right, 8) || !near(col.padding.Bottom, 10) {
		t.Fatalf("padding = %+v", col.padding)
	}

	titleView, ok := view.FindViewById[View]("title")
	if !ok {
		t.Fatal("title not found by ID")
	}
	title := titleView.content.(*TextView)
	if title.GetText() != "Counter" {
		t.Fatalf("title = %q", title.GetText())
	}
	if !near(titleView.resolvedFontSize(), 20) || !titleView.resolvedBold() {
		t.Fatalf("font = %v bold=%v", titleView.resolvedFontSize(), titleView.resolvedBold())
	}
	if c := titleView.resolvedTextColor(); c.A != 0x80 || c.R != 0x11 {
		t.Fatalf("text color = %+v", c)
	}
	if titleView.Context().Resources() != res {
		t.Fatal("inflated view does not see the resources")
	}

	btnView, ok := view.FindViewById[View]("action")
	if !ok {
		t.Fatal("action view not found")
	}
	btn, ok := view.FindViewByName[Button]("action")
	if !ok {
		t.Fatal("Button widget not found")
	}
	if btn.GetText() != "Add" {
		t.Fatalf("button text = %q", btn.GetText())
	}
	if got, ok := view.FindViewByName[TextView]("title"); !ok || got.GetText() != "Counter" {
		t.Fatal("TextView widget not found")
	}

	root.SetContent(view)
	root.Process()
	if btnView.GetWidth() < 120 {
		t.Fatalf("button width = %v, want >= 120", btnView.GetWidth())
	}
	if titleView.absoluteBounds().Left < 8 {
		t.Fatalf("title absolute left = %v, want >= 8", titleView.absoluteBounds().Left)
	}

	clicks := 0
	btnView.OnClick(func(*Event) { clicks++ })
	b := btnView.absoluteBounds()
	root.mouseDown(b.Left+2, b.Top+2, MouseLeft)
	root.mouseUp(b.Left+2, b.Top+2, MouseLeft)
	if clicks != 1 {
		t.Fatalf("clicks = %d", clicks)
	}

	// Each Inflate creates a fresh tree.
	other, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatalf("second Inflate: %v", err)
	}
	otherTitle, ok := other.FindViewById[View]("title")
	if !ok {
		t.Fatal("second tree title not found")
	}
	if other == view || otherTitle == titleView {
		t.Fatal("Inflate reused view instances")
	}
	otherTitle.content.(*TextView).SetText("changed")
	if title.GetText() != "Counter" {
		t.Fatal("inflated trees share state")
	}
}

func TestInflateInclude(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"layout/header.xml": `<TextView id="@+id/header" text="Header" />`,
		"layout/main.xml": `<LinearLayout orientation="vertical">
			<include layout="@layout/header" />
			<Button id="@+id/ok" text="OK" />
		</LinearLayout>`,
	})
	ctx := &testContext{}
	view, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatalf("Inflate: %v", err)
	}
	if _, ok := view.FindViewById[View]("header"); !ok {
		t.Fatal("included header not found")
	}
	if _, ok := view.FindViewById[View]("ok"); !ok {
		t.Fatal("included button not found")
	}
	header, _ := view.FindViewByName[View]("missing", "header")
	direct, _ := view.FindViewById[View]("header")
	if header != direct {
		t.Fatal("FindViewByName did not use ordered name fallbacks")
	}
	col := view.content.(*LinearLayout)
	if len(col.children) != 2 {
		t.Fatalf("children = %d, want 2", len(col.children))
	}
	if col.children[0].id != ID("header") || col.children[1].id != ID("ok") {
		t.Fatalf("child order/ids = %+v", col.children)
	}
}

func TestInflateErrors(t *testing.T) {
	ctx := &testContext{}
	tests := []struct {
		name    string
		files   map[string]string
		layout  string
		want    string
		loadErr bool
	}{
		{
			name: "unknown tag",
			files: map[string]string{
				"layout/main.xml": `<Bogus />`,
			},
			want: "unknown view tag",
		},
		{
			name: "unknown attribute",
			files: map[string]string{
				"layout/main.xml": `<TextView bogus="x" />`,
			},
			want: "unknown attribute",
		},
		{
			name: "missing string",
			files: map[string]string{
				"layout/main.xml": `<TextView text="@string/missing" />`,
			},
			want: "string resource",
		},
		{
			name: "missing color",
			files: map[string]string{
				"layout/main.xml": `<View background="@color/missing" />`,
			},
			want: "color resource",
		},
		{
			name: "bad layout dimen",
			files: map[string]string{
				"layout/main.xml": `<TextView textSize="abc" />`,
			},
			want: "invalid length",
		},
		{
			name: "duplicate id",
			files: map[string]string{
				"layout/main.xml": `<LinearLayout><TextView id="@+id/x" /><Button id="@+id/x" /></LinearLayout>`,
			},
			want: "duplicate id",
		},
		{
			name: "include cycle",
			files: map[string]string{
				"layout/a.xml": `<LinearLayout><include layout="@layout/b" /></LinearLayout>`,
				"layout/b.xml": `<LinearLayout><include layout="@layout/a" /></LinearLayout>`,
			},
			layout: "a",
			want:   "include cycle",
		},
		{
			name: "missing include",
			files: map[string]string{
				"layout/main.xml": `<LinearLayout><include layout="@layout/nope" /></LinearLayout>`,
			},
			want: "not found",
		},
		{
			name: "text inside not allowed",
			files: map[string]string{
				"layout/main.xml": `<LinearLayout>hello</LinearLayout>`,
			},
			want: "cannot contain text",
		},
		{
			name: "text child in text view",
			files: map[string]string{
				"layout/main.xml": `<TextView><View /></TextView>`,
			},
			want: "cannot contain child",
		},
		{
			name: "bad values color",
			files: map[string]string{
				"values/colors.xml": `<resources><color name="x">not-a-color</color></resources>`,
				"layout/main.xml":   `<View />`,
			},
			loadErr: true,
			want:    "color",
		},
		{
			name: "bad values dimen",
			files: map[string]string{
				"values/dimens.xml": `<resources><dimen name="x">12</dimen></resources>`,
				"layout/main.xml":   `<View />`,
			},
			loadErr: true,
			want:    "must end in dp",
		},
		{
			name: "duplicate string",
			files: map[string]string{
				"values/strings.xml": `<resources><string name="x">a</string><string name="x">b</string></resources>`,
				"layout/main.xml":    `<View />`,
			},
			loadErr: true,
			want:    "duplicate string",
		},
		{
			name: "unknown values element",
			files: map[string]string{
				"values/strings.xml": `<resources><bogus name="x">a</bogus></resources>`,
				"layout/main.xml":    `<View />`,
			},
			loadErr: true,
			want:    "unknown values element",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mfs := fstest.MapFS{}
			for name, data := range tt.files {
				mfs[name] = &fstest.MapFile{Data: []byte(data)}
			}
			res, err := LoadResources(mfs)
			if tt.loadErr {
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("LoadResources error = %v, want %q", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadResources: %v", err)
			}
			name := tt.layout
			if name == "" {
				name = "main"
			}
			_, err = res.Inflate(ctx, name)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Inflate error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestLoadResourcesDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "layout"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("layout/main.xml", `<TextView id="@+id/title" text="From disk" />`)

	res, err := LoadResourcesDir(dir)
	if err != nil {
		t.Fatalf("LoadResourcesDir: %v", err)
	}
	view, err := res.Inflate(&testContext{}, "main")
	if err != nil {
		t.Fatalf("Inflate: %v", err)
	}
	title, ok := view.FindViewById[View]("title")
	if !ok || title.content.(*TextView).GetText() != "From disk" {
		t.Fatal("layout did not load from directory")
	}
}
