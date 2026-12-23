package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

type fixedMeasureWidget struct {
	width, height float32
}

func (w fixedMeasureWidget) MeasureContent(*View, Canvas, MeasureSpec, MeasureSpec) Size {
	return Size{Width: w.width, Height: w.height}
}

func fixedMeasureView(ctx Context, width, height float32) *View {
	return NewCustomView(ctx, fixedMeasureWidget{width: width, height: height})
}

func TestLengthResolution(t *testing.T) {
	for _, test := range []struct {
		name                 string
		length               Length
		available            float32
		windowWidth, windowH float32
		want                 float32
	}{
		{name: "dip", length: DIP(18), available: 400, windowWidth: 800, windowH: 600, want: 18},
		{name: "percent", length: Percent(25), available: 400, windowWidth: 800, windowH: 600, want: 100},
		{name: "window width", length: WindowWidthPercent(25), available: 400, windowWidth: 800, windowH: 600, want: 200},
		{name: "window height", length: WindowHeightPercent(25), available: 400, windowWidth: 800, windowH: 600, want: 150},
		{name: "negative clamps", length: DIP(-10), available: 400, windowWidth: 800, windowH: 600, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := test.length.Resolve(test.available, test.windowWidth, test.windowH)
			if !ok || got != test.want {
				t.Fatalf("Resolve = %v, %v, want %v, true", got, ok, test.want)
			}
		})
	}
	if _, ok := (Length{}).Resolve(100, 100, 100); ok {
		t.Fatal("unset Length resolved as a value")
	}
}

func TestPercentAndWindowLengthsMeasureAcrossLayouts(t *testing.T) {
	ctx := &testContext{}
	layouts := []struct {
		name string
		new  func() ViewRef
	}{
		{
			name: "frame",
			new: func() ViewRef {
				return NewFrameLayout(ctx)
			},
		},
		{
			name: "linear",
			new: func() ViewRef {
				return NewLinearLayout(ctx, Horizontal)
			},
		},
		{
			name: "flex",
			new: func() ViewRef {
				return NewFlexLayout(ctx).SetDirection(FlexRow)
			},
		},
		{
			name: "grid",
			new: func() ViewRef {
				return NewGridLayout(ctx).SetColumns(GridFractionTrack(1))
			},
		},
	}
	for _, test := range layouts {
		t.Run(test.name, func(t *testing.T) {
			host := NewViewHost(ctx, 400, 200, nil)
			layout := test.new()
			child := fixedMeasureView(ctx, 10, 10)
			child.SetLayoutSize(Percent(50), WindowHeightPercent(50))
			switch group := layout.(type) {
			case *FrameLayout:
				group.AddView(child)
			case *LinearLayout:
				group.AddView(child)
			case *FlexLayout:
				group.AddView(child)
			case *GridLayout:
				group.AddView(child)
			default:
				t.Fatalf("unsupported layout %T", layout)
			}
			host.SetContentView(layout)
			host.Paint(&fakeCanvas{})
			if child.GetWidth() != 200 || child.GetHeight() != 100 {
				t.Fatalf("child size = %vx%v, want 200x100", child.GetWidth(), child.GetHeight())
			}
			host.Resize(600, 300)
			host.Paint(&fakeCanvas{})
			if child.GetWidth() != 300 || child.GetHeight() != 150 {
				t.Fatalf(
					"resized child = %vx%v, want 300x150",
					child.GetWidth(), child.GetHeight(),
				)
			}
		})
	}
}

func TestFlexBasisUsesRetainedLength(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 400, 200, nil)
	flex := NewFlexLayout(ctx).SetDirection(FlexRow)
	child := fixedMeasureView(ctx, 30, 20)
	child.SetHeight(20)
	child.SetFlexItem(FlexItem{
		Shrink:      0,
		Basis:       FlexBasisAuto,
		BasisLength: Percent(50),
	})
	flex.AddView(child)
	host.SetContentView(flex)
	host.Paint(&fakeCanvas{})
	if child.GetWidth() != 200 || child.GetHeight() != 20 {
		t.Fatalf("flex child size = %vx%v, want 200x20", child.GetWidth(), child.GetHeight())
	}
}

func TestMaximumMinimumAndAspectRatioConstraints(t *testing.T) {
	t.Run("max percent", func(t *testing.T) {
		ctx := &testContext{}
		host := NewViewHost(ctx, 400, 200, nil)
		frame := NewFrameLayout(ctx)
		child := fixedMeasureView(ctx, 300, 20)
		child.SetMaximumWidthLength(Percent(25))
		frame.AddView(child)
		host.SetContentView(frame)
		host.Paint(&fakeCanvas{})
		if child.GetWidth() != 100 {
			t.Fatalf("max-width child width = %v, want 100", child.GetWidth())
		}
	})

	t.Run("minimum", func(t *testing.T) {
		ctx := &testContext{}
		host := NewViewHost(ctx, 400, 200, nil)
		frame := NewFrameLayout(ctx)
		child := fixedMeasureView(ctx, 20, 20)
		child.SetMinimumWidth(80)
		frame.AddView(child)
		host.SetContentView(frame)
		host.Paint(&fakeCanvas{})
		if child.GetWidth() != 80 {
			t.Fatalf("minimum child width = %v, want 80", child.GetWidth())
		}
	})

	for _, test := range []struct {
		name                        string
		setup                       func(*View)
		desiredWidth, desiredHeight float32
		wantW, wantH                float32
	}{
		{
			name:  "derive height",
			setup: func(v *View) { v.SetWidth(120); v.SetAspectRatio(2) },
			wantW: 120,
			wantH: 60,
		},
		{
			name:  "derive width",
			setup: func(v *View) { v.SetHeight(50); v.SetAspectRatio(2) },
			wantW: 100,
			wantH: 50,
		},
		{
			name:  "both explicit win",
			setup: func(v *View) { v.SetSize(120, 30); v.SetAspectRatio(2) },
			wantW: 120,
			wantH: 30,
		},
		{
			name:          "height maximum transfers to width",
			desiredWidth:  100,
			desiredHeight: 20,
			setup: func(v *View) {
				v.SetMaximumHeight(40)
				v.SetAspectRatio(2)
			},
			wantW: 80,
			wantH: 40,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := &testContext{}
			host := NewViewHost(ctx, 400, 200, nil)
			frame := NewFrameLayout(ctx)
			desiredWidth, desiredHeight := test.desiredWidth, test.desiredHeight
			if desiredWidth == 0 {
				desiredWidth = 30
			}
			if desiredHeight == 0 {
				desiredHeight = 20
			}
			child := fixedMeasureView(ctx, desiredWidth, desiredHeight)
			test.setup(child)
			frame.AddView(child)
			host.SetContentView(frame)
			host.Paint(&fakeCanvas{})
			if child.GetWidth() != test.wantW || child.GetHeight() != test.wantH {
				t.Fatalf(
					"child size = %vx%v, want %vx%v",
					child.GetWidth(), child.GetHeight(), test.wantW, test.wantH,
				)
			}
		})
	}
}

func TestXMLParsesRetainedLengthsAndConstraints(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout>` +
				`<View id="@+id/box" layout_width="50%" layout_height="25%wh" ` +
				`minWidth="20%" maxWidth="80%" aspectRatio="16/9" />` +
				`</FrameLayout>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &testContext{res: resources}
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	child, ok := root.FindViewById[View]("box")
	if !ok {
		t.Fatal("box was not inflated")
	}
	if child.lp.WidthLength != Percent(50) ||
		child.lp.HeightLength != WindowHeightPercent(25) ||
		child.minWidthLength != Percent(20) ||
		child.maxWidthLength != Percent(80) ||
		child.aspectRatio != float32(16)/9 {
		t.Fatalf(
			"inflated configuration = width %+v height %+v min %+v max %+v ratio %v",
			child.lp.WidthLength,
			child.lp.HeightLength,
			child.minWidthLength,
			child.maxWidthLength,
			child.aspectRatio,
		)
	}
	treeXML := TreeXML(child)
	for _, want := range []string{
		`layout_width="50%"`,
		`layout_height="25%wh"`,
		`minWidth="20%"`,
		`maxWidth="80%"`,
		`aspectRatio="1.7777778"`,
	} {
		if !strings.Contains(treeXML, want) {
			t.Fatalf("TreeXML missing %q:\n%s", want, treeXML)
		}
	}

	badResources, err := LoadResources(fstest.MapFS{
		"layout/bad.xml": &fstest.MapFile{Data: []byte(`<View layout_width="oops%" />`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = badResources.Inflate(&testContext{res: badResources}, "bad")
	if err == nil || !strings.Contains(err.Error(), "invalid percentage length") {
		t.Fatalf("invalid percentage inflate error = %v", err)
	}
}
