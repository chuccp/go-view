package view

import (
	"errors"
	"strings"
	"testing"
)

type testXMLBadge struct {
	*TextView
	text string
	tone string
}

func (b *testXMLBadge) SetXMLAttribute(name, value string, resources *Resources) error {
	switch name {
	case "text":
		resolved := value
		if strings.HasPrefix(value, "@string/") {
			key := strings.TrimPrefix(value, "@string/")
			text, ok := resources.String(key)
			if !ok {
				return errors.New("missing string")
			}
			resolved = text
		}
		b.text = resolved
		b.SetText(resolved)
		return nil
	case "tone":
		b.tone = value
		return nil
	default:
		return errors.New("unknown badge attribute")
	}
}

type testXMLCard struct {
	*LinearLayout
	title string
}

func (c *testXMLCard) XMLContainer() *ViewGroup { return c.ViewGroup }

func (c *testXMLCard) SetXMLAttribute(name, value string, _ *Resources) error {
	if name != "title" {
		return errors.New("unknown card attribute")
	}
	c.title = value
	return nil
}

func TestRegisterCustomViewTags(t *testing.T) {
	if err := RegisterViewTag("TestBadge", func(ctx Context) ViewRef {
		return &testXMLBadge{TextView: NewTextView(ctx)}
	}); err != nil {
		t.Fatal(err)
	}
	defer UnregisterViewTag("TestBadge")
	if err := RegisterViewTag("TestCard", func(ctx Context) ViewRef {
		layout := NewLinearLayout(ctx, Vertical)
		return &testXMLCard{LinearLayout: layout}
	}); err != nil {
		t.Fatal(err)
	}
	defer UnregisterViewTag("TestCard")

	res := loadTestResources(t, map[string]string{
		"values/strings.xml": `<resources><string name="hello">Custom hello</string></resources>`,
		"layout/main.xml": `<TestCard title="Settings">
			<TestBadge id="@+id/badge" text="@string/hello" tone="warm" textSize="18" />
			<Button text="OK" />
		</TestCard>`,
	})
	ctx := &testContext{}
	view, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	card, ok := view.content.(*testXMLCard)
	if !ok || card.title != "Settings" || card.GetChildCount() != 2 {
		t.Fatalf("card = %#v", view.content)
	}
	badgeView, found := view.FindViewById[View]("badge")
	if !found {
		t.Fatal("badge not found")
	}
	badge, ok := badgeView.content.(*testXMLBadge)
	if !ok || badge.text != "Custom hello" || badge.tone != "warm" {
		t.Fatalf("badge = %#v", badge)
	}
	if badge.GetText() != "Custom hello" || !near(badgeView.resolvedFontSize(), 18) {
		t.Fatalf("badge text=%q size=%v", badge.GetText(), badgeView.resolvedFontSize())
	}
}

func TestCustomViewTagValidationAndErrors(t *testing.T) {
	if err := RegisterViewTag("TextView", func(Context) ViewRef { return nil }); err == nil {
		t.Fatal("built-in tag replacement was accepted")
	}
	if err := RegisterViewTag("bad tag", func(Context) ViewRef { return nil }); err == nil {
		t.Fatal("invalid tag was accepted")
	}

	if err := RegisterViewTag("TestStrictCard", func(ctx Context) ViewRef {
		layout := NewLinearLayout(ctx, Vertical)
		return &testXMLCard{LinearLayout: layout}
	}); err != nil {
		t.Fatal(err)
	}
	defer UnregisterViewTag("TestStrictCard")
	if err := RegisterViewTag("TestStrictCard", func(Context) ViewRef { return nil }); err == nil {
		t.Fatal("duplicate custom tag was accepted")
	}

	res := loadTestResources(t, map[string]string{
		"layout/main.xml": `<TestStrictCard unknown="x" />`,
	})
	_, err := res.Inflate(&testContext{}, "main")
	if err == nil || !strings.Contains(err.Error(), "unknown card attribute") {
		t.Fatalf("err = %v", err)
	}
}

func TestSurfaceViewXMLTag(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"layout/main.xml": `<SurfaceView id="@+id/video" layout_width="640" layout_height="360" />`,
	})
	view, err := res.Inflate(&testContext{}, "main")
	if err != nil {
		t.Fatal(err)
	}
	surface, ok := view.content.(*surfaceViewContent)
	if !ok {
		t.Fatalf("root content = %T", view.content)
	}
	if surface.owner == nil || view.tag != "SurfaceView" {
		t.Fatalf("surface tag = %q", view.tag)
	}
}
