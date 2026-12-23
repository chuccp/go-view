package view

import (
	encodingxml "encoding/xml"
	"strconv"
	"strings"
	"testing"
)

func TestTreeXMLDescribesRuntimeState(t *testing.T) {
	ctx := &testContext{}
	root := NewLinearLayout(ctx, Vertical)
	root.SetTag("LinearLayout")
	root.SetPadding(8, 8, 8, 8)

	title := NewTextView(ctx, `A & "B"`)
	title.SetTag("TextView")
	title.SetID(ID("title"))
	title.SetVisibility(Gone)
	title.SetEnabled(false)
	root.AddView(title, LayoutParams{
		Width:   MatchParent,
		Height:  WrapContent,
		Gravity: GravityRight,
		Margins: Insets{Top: 4},
	})

	check := NewCheckBox(ctx, "Enabled")
	check.SetChecked(true)
	root.AddView(check)

	xml := TreeXML(root)
	for _, want := range []string{
		`<LinearLayout layout_width="wrap_content" layout_height="wrap_content"`,
		`<TextView id="` + strconv.Itoa(ID("title")) + `"`,
		`layout_width="match_parent" layout_height="wrap_content"`,
		`layout_gravity="right" layout_margin="0 4 0 0"`,
		`visibility="gone" enabled="false"`,
		`text="A &amp; &#34;B&#34;"`,
		`<CheckBox`,
		`checked="true"`,
	} {
		if !strings.Contains(xml, want) {
			t.Fatalf("TreeXML missing %q:\n%s", want, xml)
		}
	}
	var document struct {
		XMLName encodingxml.Name
	}
	if err := encodingxml.Unmarshal([]byte(xml), &document); err != nil {
		t.Fatalf("TreeXML is not well-formed XML: %v\n%s", err, xml)
	}

	title.SetText("Updated")
	title.SetVisibility(Visible)
	title.SetEnabled(true)
	updated := TreeXML(root)
	if !strings.Contains(updated, `text="Updated"`) ||
		strings.Contains(updated, `visibility="gone"`) {
		t.Fatalf("TreeXML did not follow runtime changes:\n%s", updated)
	}
}

func TestTreeXMLUsesSafeElementNames(t *testing.T) {
	ctx := &testContext{}
	custom := NewView(ctx)
	custom.SetTag("not an xml name")

	xml := TreeXML(custom)
	if !strings.Contains(xml, `<View `) ||
		!strings.Contains(xml, `runtime_tag="not an xml name"`) {
		t.Fatalf("unsafe tag was not preserved as an attribute:\n%s", xml)
	}
}
