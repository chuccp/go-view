package goview

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"github.com/chuccp/go-view/view"
)

type renderContext struct {
	res *view.Resources
}

func (c *renderContext) Theme() *view.Theme          { return view.LightTheme() }
func (c *renderContext) Density() float32            { return 1 }
func (c *renderContext) Resources() *view.Resources  { return c.res }
func (c *renderContext) Deadline() (time.Time, bool) { return context.Background().Deadline() }
func (c *renderContext) Done() <-chan struct{}       { return context.Background().Done() }
func (c *renderContext) Err() error                  { return context.Background().Err() }
func (c *renderContext) Value(key any) any           { return context.Background().Value(key) }
func (c *renderContext) IsUIThread() bool            { return true }

type renderCanvas struct {
	calls []string
}

func (c *renderCanvas) Save()    {}
func (c *renderCanvas) Restore() {}
func (c *renderCanvas) Translate(dx, dy float32) {
	c.calls = append(c.calls, fmt.Sprintf("translate %v,%v", dx, dy))
}
func (c *renderCanvas) Transform(view.Matrix) {}
func (c *renderCanvas) Alpha(float32)         {}
func (c *renderCanvas) ClipRect(r view.Rect)  { c.calls = append(c.calls, fmt.Sprintf("clip %v", r)) }
func (c *renderCanvas) ClipRoundRect(r view.Rect, radius float32) {
	c.calls = append(c.calls, fmt.Sprintf("clip round %v r=%v", r, radius))
}
func (c *renderCanvas) DrawRect(r view.Rect, p view.Paint) {
	c.calls = append(c.calls, fmt.Sprintf("rect %v %v", r, p.Color))
}
func (c *renderCanvas) DrawRoundRect(r view.Rect, radius float32, p view.Paint) {
	c.calls = append(c.calls, fmt.Sprintf("round %v r=%v %v", r, radius, p.Color))
}
func (c *renderCanvas) DrawText(s string, x, y float32, p view.Paint) {
	c.calls = append(c.calls, fmt.Sprintf("text %q at %v,%v size=%v", s, x, y, p.TextSize))
}
func (c *renderCanvas) MeasureText(s string, p view.Paint) view.Size {
	size := p.TextSize
	if size <= 0 {
		size = 14
	}
	return view.Size{Width: float32(utf8.RuneCountInString(s)) * size * 0.6, Height: size * 1.4}
}
func (c *renderCanvas) DrawImage(img *view.Image, r view.Rect, p view.Paint) {
	c.calls = append(c.calls, fmt.Sprintf("image %v", r))
}

func TestResourceLayoutPaints(t *testing.T) {
	res, err := view.LoadResources(fstest.MapFS{
		"values/strings.xml": &fstest.MapFile{Data: []byte(`<resources><string name="app_title">计数器</string><string name="count_zero">点击次数：0</string><string name="add">加一</string></resources>`)},
		"layout/main.xml":    &fstest.MapFile{Data: []byte(`<LinearLayout orientation="vertical" gravity="center" gap="12" padding="20"><TextView id="@+id/title" text="@string/app_title" textSize="20" bold="true" /><TextView id="@+id/count" text="@string/count_zero" textSize="16" /><Button id="@+id/add" text="@string/add" /></LinearLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &renderContext{res: res}
	host := view.NewViewHost(ctx, 460, 320, nil)
	root, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	host.SetContentView(root)
	c := &renderCanvas{}
	host.Paint(c)

	drawn := strings.Join(c.calls, "\n")
	for _, want := range []string{
		`text "计数器"`,
		`text "点击次数：0"`,
		`text "加一"`,
		"round",
	} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("draw calls missing %q:\n%s", want, drawn)
		}
	}
}
