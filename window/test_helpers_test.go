package window

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// fakeBackend is a headless platform backend. Every native window forwards
// visibility and activation to its system.Host synchronously.
type fakeBackend struct {
	opts              system.Options
	windows           []*fakeNativeWindow
	quit              bool
	closed            bool
	dark              bool
	clipboard         string
	clipboardData     system.ClipboardData
	displays          []system.Display
	notifications     []system.NotificationOptions
	notificationClick func(string)
	shellCalls        []string
	powerHandler      func(system.PowerEvent)
	onBattery         bool
	idleTime          time.Duration
	keepAwakeCount    int
	globalShortcuts   map[string]func()
	menu              []system.MenuItem
	menuFn            func(int)
	noTransparent     bool
}

func (b *fakeBackend) SupportsTransparentWindows() bool { return !b.noTransparent }

func (b *fakeBackend) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	b.opts = opts
	w := &fakeNativeWindow{
		host:          host,
		width:         float32(opts.Width),
		height:        float32(opts.Height),
		borderVisible: true,
	}
	b.windows = append(b.windows, w)
	return w, nil
}

func (b *fakeBackend) Run() error           { return nil }
func (b *fakeBackend) Quit()                { b.quit = true }
func (b *fakeBackend) Close()               { b.closed = true }
func (b *fakeBackend) IsUIThread() bool     { return true }
func (b *fakeBackend) SystemDarkMode() bool { return b.dark }
func (b *fakeBackend) GetClipboardText() (string, bool) {
	return b.clipboard, b.clipboard != ""
}
func (b *fakeBackend) SetClipboardText(text string) bool {
	b.clipboard = text
	b.clipboardData = system.ClipboardData{Items: []system.ClipboardItem{{
		MIME: "text/plain", Data: []byte(text),
	}}}
	return true
}

func (b *fakeBackend) ReadClipboard(formats []string) (system.ClipboardData, error) {
	requested := make(map[string]bool, len(formats))
	for _, format := range formats {
		requested[format] = true
	}
	result := system.ClipboardData{
		Items: make([]system.ClipboardItem, 0, len(b.clipboardData.Items)),
		Files: append([]string(nil), b.clipboardData.Files...),
	}
	for _, item := range b.clipboardData.Items {
		if len(requested) == 0 || requested[item.MIME] {
			result.Items = append(result.Items, system.ClipboardItem{
				MIME: item.MIME,
				Data: append([]byte(nil), item.Data...),
			})
		}
	}
	if len(requested) > 0 && !requested["text/uri-list"] {
		result.Files = nil
	}
	return result, nil
}

func (b *fakeBackend) WriteClipboard(data system.ClipboardData) error {
	b.clipboardData = system.ClipboardData{
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		b.clipboardData.Items = append(b.clipboardData.Items, system.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
		if item.MIME == "text/plain" {
			b.clipboard = string(item.Data)
		}
	}
	return nil
}

func (b *fakeBackend) ClearClipboard() error {
	b.clipboard = ""
	b.clipboardData = system.ClipboardData{}
	return nil
}

func (b *fakeBackend) Displays() []system.Display {
	if len(b.displays) > 0 {
		return append([]system.Display(nil), b.displays...)
	}
	return []system.Display{{
		ID:          "test-display",
		Bounds:      view.Rect{Right: 1920, Bottom: 1080},
		WorkArea:    view.Rect{Right: 1920, Bottom: 1080},
		ScaleFactor: 1,
		Primary:     true,
	}}
}

func (b *fakeBackend) ShowNotification(options system.NotificationOptions) error {
	b.notifications = append(b.notifications, options)
	return nil
}

func (b *fakeBackend) CloseNotification(id string) error {
	b.notifications = slices.DeleteFunc(b.notifications, func(notification system.NotificationOptions) bool {
		return notification.ID == id
	})
	return nil
}

func (b *fakeBackend) ClearNotifications() error {
	b.notifications = nil
	return nil
}

func (b *fakeBackend) SetNotificationClickHandler(handler func(string)) bool {
	b.notificationClick = handler
	return true
}

func (b *fakeBackend) OpenExternal(address string) error {
	b.shellCalls = append(b.shellCalls, "external:"+address)
	return nil
}

func (b *fakeBackend) OpenPath(path string) error {
	b.shellCalls = append(b.shellCalls, "path:"+path)
	return nil
}

func (b *fakeBackend) ShowInFolder(path string) error {
	b.shellCalls = append(b.shellCalls, "reveal:"+path)
	return nil
}

func (b *fakeBackend) Trash(path string) error {
	b.shellCalls = append(b.shellCalls, "trash:"+path)
	return nil
}

func (b *fakeBackend) Beep() error {
	b.shellCalls = append(b.shellCalls, "beep")
	return nil
}

func (b *fakeBackend) KeepAwake(string, bool) (func(), error) {
	b.keepAwakeCount++
	return func() { b.keepAwakeCount-- }, nil
}

func (b *fakeBackend) IsOnBattery() bool       { return b.onBattery }
func (b *fakeBackend) IdleTime() time.Duration { return b.idleTime }

func (b *fakeBackend) SetPowerEventHandler(handler func(system.PowerEvent)) bool {
	b.powerHandler = handler
	return true
}

func (b *fakeBackend) SetMenu(items []system.MenuItem, handler func(int)) {
	b.menu = append([]system.MenuItem(nil), items...)
	b.menuFn = handler
}

func (b *fakeBackend) RegisterGlobalShortcut(
	shortcut system.Shortcut,
	handler func(),
) (system.GlobalShortcutHandle, error) {
	if b.globalShortcuts == nil {
		b.globalShortcuts = make(map[string]func())
	}
	key := fmt.Sprintf("%t:%t:%t:%t:%s",
		shortcut.Ctrl, shortcut.Shift, shortcut.Alt, shortcut.Command, shortcut.Key)
	if _, exists := b.globalShortcuts[key]; exists {
		return nil, errors.New("goview: global shortcut already registered")
	}
	b.globalShortcuts[key] = handler
	return shortcutTestHandle(func() {
		delete(b.globalShortcuts, key)
	}), nil
}

type shortcutTestHandle func()

func (h shortcutTestHandle) Close() error {
	h()
	return nil
}

type fakeNativeWindow struct {
	host              system.Host
	width             float32
	height            float32
	density           float32
	x, y              int
	title             string
	shown             bool
	shownInactive     bool
	destroyed         bool
	dirtyRect         view.Rect
	dirty             bool
	openFiles         []string
	savePath          string
	confirm           bool
	lastFileOptions   system.FileDialogOptions
	lastConfirmChoice system.ConfirmDialogOptions
	windowState       system.WindowState
	minWidth          int
	minHeight         int
	maxWidth          int
	maxHeight         int
	alwaysOnTop       bool
	opacity           float32
	ignoreMouse       bool
	attentionRequests int
	modal             bool
	modalParent       system.Window
	stateHandler      func(system.WindowState)
	contextMenuItems  []system.MenuItem
	contextMenuFn     func(int)
	icon              *view.Image
	dragCount         int
	invalidateCount   int
	titleBarInsets    view.Insets
	borderVisible     bool
}

func (w *fakeNativeWindow) Show() {
	w.shown = true
	w.host.Visible(true)
	w.host.Activate(true)
}
func (w *fakeNativeWindow) ShowInactive() {
	w.shown = true
	w.shownInactive = true
	w.host.Visible(true)
}
func (w *fakeNativeWindow) Hide()                 { w.shown = false; w.host.Visible(false) }
func (w *fakeNativeWindow) Focus()                { w.host.Activate(true) }
func (w *fakeNativeWindow) SetTitle(title string) { w.title = title }
func (w *fakeNativeWindow) SetSize(width, height int) {
	w.width, w.height = float32(width), float32(height)
}
func (w *fakeNativeWindow) SetPosition(x, y int) { w.x, w.y = x, y }
func (w *fakeNativeWindow) Invalidate()          { w.invalidateCount++ }
func (w *fakeNativeWindow) InvalidateRect(r view.Rect) {
	w.dirtyRect = r
	w.dirty = true
}
func (w *fakeNativeWindow) Wake()    {}
func (w *fakeNativeWindow) Destroy() { w.destroyed = true }
func (w *fakeNativeWindow) Metrics() (float32, float32, float32) {
	density := w.density
	if density <= 0 {
		density = 1
	}
	return w.width, w.height, density
}

func (w *fakeNativeWindow) SetIcon(icon *view.Image) error {
	w.icon = icon
	return nil
}
func (w *fakeNativeWindow) BeginDrag()                  { w.dragCount++ }
func (w *fakeNativeWindow) TitleBarInsets() view.Insets { return w.titleBarInsets }
func (w *fakeNativeWindow) SetBorderVisible(visible bool) {
	w.borderVisible = visible
}

func (w *fakeNativeWindow) WindowBounds() (int, int, int, int) {
	return w.x, w.y, int(w.width + 0.5), int(w.height + 0.5)
}

func (w *fakeNativeWindow) PopupContextMenu(
	items []system.MenuItem,
	handler func(id int),
	_, _ float32,
) bool {
	w.contextMenuItems = append([]system.MenuItem(nil), items...)
	w.contextMenuFn = handler
	return true
}

// testWindow records every lifecycle callback shared by tests. It implements
// all optional Window interfaces; fields control back and close behavior.
type testWindow struct {
	name string
	log  *[]string

	ctx      *Context
	saved    *Bundle
	onCreate func(*Context, *Bundle)

	backHandled  bool
	closeAllowed bool
}

func newTestWindow(name string, log *[]string) *testWindow {
	return &testWindow{name: name, log: log, closeAllowed: true}
}

func (w *testWindow) record(event string) {
	if w.log != nil {
		*w.log = append(*w.log, w.name+":"+event)
	}
}

func (w *testWindow) OnCreate(ctx *Context, saved *Bundle) {
	w.ctx = ctx
	w.saved = saved
	w.record("create")
	if w.onCreate != nil {
		w.onCreate(ctx, saved)
	}
}
func (w *testWindow) OnShow()       { w.record("show") }
func (w *testWindow) OnActivate()   { w.record("activate") }
func (w *testWindow) OnDeactivate() { w.record("deactivate") }
func (w *testWindow) OnHide()       { w.record("hide") }
func (w *testWindow) OnDestroy()    { w.record("destroy") }
func (w *testWindow) OnWindowFocusChanged(focused bool) {
	if focused {
		w.record("focus:true")
	} else {
		w.record("focus:false")
	}
}
func (w *testWindow) OnBackPressed() bool {
	w.record("back")
	return w.backHandled
}
func (w *testWindow) OnCloseRequested() bool {
	w.record("close-request")
	return w.closeAllowed
}

func newTestHost(backend *fakeBackend) *windowHost {
	return &windowHost{
		app:      &ApplicationBase{},
		theme:    view.LightTheme(),
		title:    "test",
		platform: backend,
		registry: make(map[string]func() Window),
	}
}

func newRootCore(t *testing.T, w Window) (*windowCore, *windowHost, *fakeBackend) {
	t.Helper()
	return newRootCoreFactory(t, func() Window { return w })
}

func newRootCoreFactory(t *testing.T, factory func() Window) (*windowCore, *windowHost, *fakeBackend) {
	t.Helper()
	return newRootCoreWithBackend(t, factory, &fakeBackend{})
}

func newRootCoreWithBackend(t *testing.T, factory func() Window, backend *fakeBackend) (*windowCore, *windowHost, *fakeBackend) {
	t.Helper()
	host := newTestHost(backend)
	core, err := newWindowCore(host, factory, system.Options{
		Title:     "test",
		Width:     400,
		Height:    300,
		Resizable: true,
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	host.addRoot(core)
	t.Cleanup(func() {
		for _, root := range host.rootSnapshot() {
			if !root.destroyed {
				root.finish()
				if !root.destroyed {
					root.closeNow()
				}
			}
		}
	})
	core.create(nil)
	core.show()
	return core, host, backend
}

func events(log []string, prefix string) []string {
	var out []string
	for _, entry := range log {
		if len(entry) >= len(prefix) && entry[:len(prefix)] == prefix {
			out = append(out, entry[len(prefix):])
		}
	}
	return out
}
