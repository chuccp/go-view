package view

import "testing"

func TestContentRegionRendersStateThroughFramework(t *testing.T) {
	ctx := &testContext{}
	host := NewFrameLayout(ctx)
	host.SetSize(200, 80)
	region := NewContentRegion(host, "first", func(value string) ViewRef {
		return NewTextView(ctx, value)
	})
	if region == nil || host.GetChildCount() != 1 {
		t.Fatal("content region did not render its initial value")
	}
	if !region.Set("second") {
		t.Fatal("content region rejected a state change")
	}
	root := newViewRoot(ctx, &fakeCanvas{}, 200, 80)
	root.SetContent(host)
	root.Process()
	if host.GetChildCount() != 1 {
		t.Fatalf("content region children = %d", host.GetChildCount())
	}
	child, ok := host.GetChildAt(0).content.(*TextView)
	if !ok || child.GetText() != "second" {
		t.Fatalf("content region child = %#v", host.GetChildAt(0).content)
	}
	if !region.Set("third") {
		t.Fatal("attached content region rejected a state change")
	}
	root.Process()
	child, ok = host.GetChildAt(0).content.(*TextView)
	if !ok || child.GetText() != "third" {
		t.Fatalf("attached content region child = %#v", host.GetChildAt(0).content)
	}
}
