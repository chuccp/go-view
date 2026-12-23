package view

import (
	"context"
	"errors"
	"slices"
	"time"
	"unicode/utf8"
)

type testContext struct {
	theme            *Theme
	density          float32
	res              *Resources
	clipboard        string
	clipboardSet     bool
	clipboardData    ClipboardData
	announcement     string
	announcePriority AccessibilityAnnouncementPriority
	dragCount        int
	cursor           CursorShape
	cursorSet        bool
	cursorChanges    []CursorShape
	lifecycle        context.Context
	actions          map[string]ViewAction
	themeStyle       string
}

func (c *testContext) BindViewAction(id string, action ViewAction) error {
	if c.actions == nil {
		c.actions = make(map[string]ViewAction)
	}
	if _, exists := c.actions[id]; exists {
		return errors.New("duplicate action")
	}
	c.actions[id] = action
	return nil
}

func (c *testContext) ResolveViewAction(id string) (ViewAction, bool) {
	action, ok := c.actions[id]
	return action, ok
}

func (c *testContext) ThemeStyleName() string { return c.themeStyle }

func (c *testContext) SetCursor(shape CursorShape) {
	c.cursor = shape
	c.cursorSet = true
	c.cursorChanges = append(c.cursorChanges, shape)
}

func (c *testContext) BeginDrag() { c.dragCount++ }

func (c *testContext) Theme() *Theme {
	if c.theme == nil {
		return LightTheme()
	}
	return c.theme
}

func (c *testContext) Density() float32 {
	if c.density <= 0 {
		return 1
	}
	return c.density
}

func (c *testContext) Resources() *Resources { return c.res }

func (c *testContext) lifecycleContext() context.Context {
	if c.lifecycle != nil {
		return c.lifecycle
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.lifecycle = ctx
	_ = cancel
	return ctx
}

func (c *testContext) Deadline() (time.Time, bool) { return c.lifecycleContext().Deadline() }
func (c *testContext) Done() <-chan struct{}       { return c.lifecycleContext().Done() }
func (c *testContext) Err() error                  { return c.lifecycleContext().Err() }
func (c *testContext) Value(key any) any           { return c.lifecycleContext().Value(key) }

func (c *testContext) IsUIThread() bool { return true }

func (c *testContext) Clipboard() Clipboard { return c }

func (c *testContext) Supported() bool { return true }

func (c *testContext) Read(formats ...string) (ClipboardData, error) {
	if len(c.clipboardData.Items) > 0 || len(c.clipboardData.Files) > 0 {
		out := ClipboardData{Files: append([]string(nil), c.clipboardData.Files...)}
		for _, item := range c.clipboardData.Items {
			if len(formats) == 0 || slices.Contains(formats, item.MIME) {
				out.Items = append(out.Items, ClipboardItem{
					MIME: item.MIME,
					Data: append([]byte(nil), item.Data...),
				})
			}
		}
		return out, nil
	}
	if c.clipboardSet && (len(formats) == 0 || slices.Contains(formats, "text/plain")) {
		return ClipboardData{Items: []ClipboardItem{{
			MIME: "text/plain",
			Data: []byte(c.clipboard),
		}}}, nil
	}
	return ClipboardData{}, nil
}

func (c *testContext) Write(data ClipboardData) error {
	c.clipboardData = ClipboardData{
		Items: make([]ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		c.clipboardData.Items = append(c.clipboardData.Items, ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
		if item.MIME == "text/plain" {
			c.clipboard = string(item.Data)
			c.clipboardSet = true
		}
	}
	return nil
}

func (c *testContext) ReadText() (string, error) {
	if !c.clipboardSet {
		return "", nil
	}
	return c.clipboard, nil
}

func (c *testContext) WriteText(text string) error {
	c.clipboard = text
	c.clipboardSet = true
	c.clipboardData = ClipboardData{Items: []ClipboardItem{{
		MIME: "text/plain",
		Data: []byte(text),
	}}}
	return nil
}

func (c *testContext) ReadFiles() ([]string, error) {
	return append([]string(nil), c.clipboardData.Files...), nil
}

func (c *testContext) WriteFiles(paths ...string) error {
	c.clipboard = ""
	c.clipboardSet = false
	c.clipboardData = ClipboardData{Files: append([]string(nil), paths...)}
	return nil
}

func (c *testContext) Clear() error {
	c.clipboard = ""
	c.clipboardSet = false
	c.clipboardData = ClipboardData{}
	return nil
}

func (c *testContext) Announce(text string, priority AccessibilityAnnouncementPriority) bool {
	c.announcement = text
	c.announcePriority = priority
	return true
}

type drawCall struct {
	op    string
	text  string
	rect  Rect
	paint Paint
}

type fakeCanvas struct {
	calls   []drawCall
	save    int
	partial bool
}

func (c *fakeCanvas) SupportsPartialPaint() bool { return c.partial }

func (c *fakeCanvas) Save()                    { c.save++ }
func (c *fakeCanvas) Restore()                 { c.save-- }
func (c *fakeCanvas) Translate(dx, dy float32) {}
func (c *fakeCanvas) Transform(Matrix)         {}
func (c *fakeCanvas) Alpha(float32)            {}
func (c *fakeCanvas) ClipRect(r Rect)          { c.record("clip", "", r, Paint{}) }
func (c *fakeCanvas) ClipRoundRect(r Rect, radius float32) {
	c.record("clip-round", "", r, Paint{})
}

func (c *fakeCanvas) DrawRect(r Rect, p Paint) {
	c.record("rect", "", r, p)
}

func (c *fakeCanvas) DrawRoundRect(r Rect, radius float32, p Paint) {
	c.record("round", "", r, p)
}

func (c *fakeCanvas) DrawRoundRectRadii(r Rect, radii CornerRadii, p Paint) {
	c.DrawRoundRect(r, maxRadius(radii), p)
}

func (c *fakeCanvas) ClipRoundRectRadii(r Rect, radii CornerRadii) {
	c.record("clip-round-round", "", r, Paint{})
}

func (c *fakeCanvas) ClipPath(path *Path) {
	if path == nil {
		return
	}
	c.record("clip-path", "path", Rect{}, Paint{})
}

func (c *fakeCanvas) DrawText(s string, x, y float32, p Paint) {
	x = AlignedTextX(x, c.MeasureText(s, p).Width, p.Align)
	c.record("text", s, Rect{Left: x, Top: y}, p)
}

func (c *fakeCanvas) DrawImage(img *Image, r Rect, p Paint) {
	c.record("image", "", r, p)
}

func (c *fakeCanvas) MeasureText(s string, p Paint) Size {
	size := p.TextSize
	if size <= 0 {
		size = 14
	}
	count := utf8.RuneCountInString(s)
	width := float32(count) * size * 0.6
	if count > 1 {
		width += float32(count-1) * p.LetterSpacing
	}
	return Size{
		Width:  max(width, 0),
		Height: size * 1.4,
	}
}

func (c *fakeCanvas) record(op, text string, r Rect, p Paint) {
	c.calls = append(c.calls, drawCall{op: op, text: text, rect: r, paint: p})
}

func newTestRoot(ctx Context, width, height float32) (*viewRoot, *fakeCanvas) {
	c := &fakeCanvas{}
	return newViewRoot(ctx, c, width, height), c
}

func near(a, b float32) bool {
	d := a - b
	return d > -0.001 && d < 0.001
}
