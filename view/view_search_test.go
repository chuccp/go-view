package view

import (
	"testing"
	"testing/fstest"
)

type searchDivWidget struct{}

func TestViewNameAndTagSearches(t *testing.T) {
	ctx := &testContext{}
	root := NewLinearLayout(ctx, Vertical)

	alpha := NewTextView(ctx, "alpha")
	alpha.SetID(ID("alpha"))
	beta := NewButton(ctx, "beta")
	beta.SetID(ID("beta"))
	gamma := NewTextView(ctx, "gamma")
	gamma.SetID(ID("gamma"))
	div := NewCustomView(ctx, &searchDivWidget{})
	div.SetTag("div")

	inner := NewFrameLayout(ctx)
	inner.AddView(gamma.View)

	root.AddView(alpha.View)
	root.AddView(beta.View)
	root.AddView(inner)
	root.AddView(div)

	if got, ok := root.FindViewByName[TextView]("missing", "alpha"); !ok || got != alpha {
		t.Fatalf("FindViewByName = %v, %v", got, ok)
	}
	if got, ok := root.FindViewByName[Button]("alpha"); ok || got != nil {
		t.Fatalf("FindViewByName with wrong type = %v, %v", got, ok)
	}
	texts := root.FindViewsByName[TextView]("alpha", "gamma")
	if len(texts) != 2 || texts[0] != alpha || texts[1] != gamma {
		t.Fatalf("FindViewsByName = %v", texts)
	}
	if got := root.FindViewsByName[TextView]("alpha", "alpha"); len(got) != 1 {
		t.Fatalf("duplicate names returned %d views", len(got))
	}

	if got, ok := root.FindViewByTag[TextView]("TextView"); !ok || got != alpha {
		t.Fatalf("FindViewByTag = %v, %v", got, ok)
	}
	if got, ok := root.FindViewByTag[Button]("Button"); !ok || got != beta {
		t.Fatalf("FindViewByTag[Button] = %v, %v", got, ok)
	}
	if got := root.FindViewsByTag[TextView]("TextView"); len(got) != 2 || got[0] != alpha || got[1] != gamma {
		t.Fatalf("FindViewsByTag[TextView] = %v", got)
	}
	if got := root.FindViewsByTag[View]("TextView"); len(got) != 2 || got[0] != alpha.View || got[1] != gamma.View {
		t.Fatalf("FindViewsByTag[View] = %v", got)
	}
	if got, ok := root.FindViewByTag[View]("div"); !ok || got != div {
		t.Fatalf("custom tag lookup = %v, %v", got, ok)
	}
	if got, ok := root.FindViewByTag[searchDivWidget]("div"); !ok || got != div.content.(*searchDivWidget) {
		t.Fatalf("typed custom tag lookup = %v, %v", got, ok)
	}
	if got, ok := root.FindViewByTag[View](""); ok || got != nil {
		t.Fatalf("empty tag matched %v", got)
	}

	if got, ok := root.FindViewById[View]("beta"); !ok || got != beta.View {
		t.Fatal("FindViewById did not find beta")
	}
	if got, ok := root.FindViewById[Button]("beta"); !ok || got != beta {
		t.Fatalf("FindViewById[Button] = %v, %v", got, ok)
	}
	if got, ok := FindWidget[Button](root, ID("beta")); !ok || got != beta {
		t.Fatalf("FindWidget = %v, %v", got, ok)
	}
}

func TestViewTagFromXML(t *testing.T) {
	res, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(`<LinearLayout><TextView id="@+id/title" /><Button id="@+id/ok" /></LinearLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &testContext{res: res}
	root, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	title, ok := root.FindViewByTag[TextView]("TextView")
	if !ok || title.GetTag() != "TextView" {
		t.Fatalf("FindViewByTag = %v, %v", title, ok)
	}
	if got := root.FindViewsByTag[Button]("Button"); len(got) != 1 || got[0].GetID() != ID("ok") {
		t.Fatalf("FindViewsByTag[Button] = %v", got)
	}
	if got, ok := root.FindViewByTag[View]("LinearLayout"); !ok || got != root {
		t.Fatal("XML root tag was not LinearLayout")
	}
}
