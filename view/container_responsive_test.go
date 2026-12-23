package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func containerRuleResources(t *testing.T) *Resources {
	t.Helper()
	resources, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": &fstest.MapFile{Data: []byte(`<resources>
			<attr name="background" format="color|reference" />
			<attr name="padding" format="dimension" />
			<attr name="textColor" format="color|reference" />
		</resources>`)},
		"values/styles.xml": &fstest.MapFile{Data: []byte(`<resources>
			<style name="WideCard">
				<item name="padding">12dp</item>
				<item name="background">#ff0000</item>
			</style>
		</resources>`)},
		"responsive/card.xml": &fstest.MapFile{Data: []byte(`<rules>
			<default layout_width="50dp" padding="4dp"
				background="#0000ff" textColor="#111111" />
			<rule minWidth="300dp" style="@style/WideCard"
				layout_width="90dp" textColor="#ffffff" />
		</rules>`)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(`<FrameLayout>
			<FrameLayout id="@+id/area" constraintArea="true"
				layout_width="200dp" layout_height="100dp">
				<View id="@+id/card" containerRules="@responsive/card"
					layout_width="40dp" layout_height="20dp" />
			</FrameLayout>
		</FrameLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return resources
}

func TestContainerRulesUseNearestConstraintAreaAndRestoreDefault(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 400, 120)
	resources := containerRuleResources(t)
	ctx.res = resources
	content, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	area, ok := content.FindViewById[FrameLayout]("area")
	if !ok {
		t.Fatal("constraint area was not inflated")
	}
	card, ok := content.FindViewById[View]("card")
	if !ok {
		t.Fatal("responsive card was not inflated")
	}
	root.SetContent(content)
	root.Process()

	// The root is 400 DIP wide, but the nearest explicit area is 200 DIP.
	if card.LayoutParams().Width != 50 || card.padding != (Insets{4, 4, 4, 4}) ||
		card.bg != RGB(0, 0, 255) || card.textColor != RGB(0x11, 0x11, 0x11) {
		t.Fatalf("narrow rule card lp=%+v padding=%+v bg=%+v text=%+v",
			card.LayoutParams(), card.padding, card.bg, card.textColor)
	}
	if card.GetWidth() != 50 {
		t.Fatalf("narrow rule measured width = %v, want 50", card.GetWidth())
	}
	if err := card.LastContainerRuleError(); err != nil {
		t.Fatalf("narrow rule error = %v", err)
	}
	if card.containerRuleApplied != 1 {
		t.Fatalf("narrow rule applications = %d, want 1", card.containerRuleApplied)
	}

	cardAddress := card
	area.SetSize(360, 100)
	root.Process()
	if card != cardAddress {
		t.Fatal("container rules replaced the retained View")
	}
	if card.LayoutParams().Width != 90 ||
		card.padding != (Insets{12, 12, 12, 12}) ||
		card.bg != RGB(255, 0, 0) ||
		card.textColor != RGB(255, 255, 255) {
		t.Fatalf("wide rule card lp=%+v padding=%+v bg=%+v text=%+v",
			card.LayoutParams(), card.padding, card.bg, card.textColor)
	}
	if card.GetWidth() != 90 {
		t.Fatalf("wide rule measured width = %v, want 90", card.GetWidth())
	}
	if card.containerRuleApplied != 2 {
		t.Fatalf("wide rule applications = %d, want 2", card.containerRuleApplied)
	}
	area.SetSize(320, 100)
	root.Process()
	if card.containerRuleApplied != 2 {
		t.Fatalf("resize inside wide rule reapplied: %d", card.containerRuleApplied)
	}

	area.SetSize(220, 100)
	root.Process()
	if card.LayoutParams().Width != 50 ||
		card.padding != (Insets{4, 4, 4, 4}) ||
		card.bg != RGB(0, 0, 255) ||
		card.textColor != RGB(0x11, 0x11, 0x11) {
		t.Fatalf("restored default card lp=%+v padding=%+v bg=%+v text=%+v",
			card.LayoutParams(), card.padding, card.bg, card.textColor)
	}
	if card.GetWidth() != 50 {
		t.Fatalf("restored measured width = %v, want 50", card.GetWidth())
	}
	if card.containerRuleApplied != 3 {
		t.Fatalf("restored default applications = %d, want 3", card.containerRuleApplied)
	}
}

func TestContainerRulesRejectUnsupportedAttributesAndRequireDefault(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"unsupported": {
			"responsive/card.xml": &fstest.MapFile{Data: []byte(`<rules>
				<default textWrap="words" />
			</rules>`)},
		},
		"missing default": {
			"responsive/card.xml": &fstest.MapFile{Data: []byte(`<rules>
				<rule minWidth="300dp" background="#ff0000" />
			</rules>`)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadResources(files)
			if err == nil || !strings.Contains(err.Error(), "container") {
				t.Fatalf("container rule load error = %v", err)
			}
		})
	}
}
