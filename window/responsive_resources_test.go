package window

import (
	"testing"
	"testing/fstest"

	"github.com/chuccp/go-view/view"
)

func TestQualifiedContentRebuildsOnceWhenWindowCrossesThreshold(t *testing.T) {
	resources, err := view.LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><TextView id="@+id/label" text="compact" /></FrameLayout>`,
		)},
		"layout-w600dp/main.xml": &fstest.MapFile{Data: []byte(
			`<FrameLayout><TextView id="@+id/label" text="wide" /></FrameLayout>`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	core, _, _ := newRootCore(t, newTestWindow("responsive", nil))
	core.resources = resources

	core.ctx.GetContentViewLayout("main")
	compact := core.content.BaseView()
	label, ok := core.ctx.FindViewById[view.TextView]("label")
	if !ok || label.GetText() != "compact" {
		t.Fatalf("initial responsive label = %v, %v", label, ok)
	}

	core.setSize(640, 300)
	wide := core.content.BaseView()
	if wide == compact {
		t.Fatal("crossing w600dp did not rebuild content")
	}
	label, _ = core.ctx.FindViewById[view.TextView]("label")
	if label.GetText() != "wide" {
		t.Fatalf("wide responsive label = %q", label.GetText())
	}

	core.setSize(700, 360)
	if core.content.BaseView() != wide {
		t.Fatal("resize inside the same qualifier rebuilt content again")
	}

	core.setSize(500, 300)
	if core.content.BaseView() == wide {
		t.Fatal("leaving w600dp did not rebuild content")
	}
	label, _ = core.ctx.FindViewById[view.TextView]("label")
	if label.GetText() != "compact" {
		t.Fatalf("restored compact label = %q", label.GetText())
	}
}
