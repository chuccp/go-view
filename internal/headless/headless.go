// Package headless provides a native-window-free backend for CI and tests.
package headless

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

const maxScreenshotDimension = 1200

var (
	errNilBackend = errors.New("goview: nil headless backend")
	errNilSession = errors.New("goview: nil headless session")
)

// Backend owns virtual windows and an in-process text clipboard. Run consumes
// queued window work until all virtual windows are idle.
type Backend struct {
	mu                 sync.RWMutex
	windows            []*Window
	live               *Live
	liveMode           bool
	settleWait         time.Duration
	density            float32
	fallbackFonts      []string
	clipboard          string
	clipboardData      system.ClipboardData
	announcement       string
	notifications      []system.NotificationOptions
	notificationClick  func(string)
	shellCalls         []string
	powerHandler       func(system.PowerEvent)
	onBattery          bool
	idleTime           time.Duration
	awakeCount         int
	shortcutHandlers   map[string]func()
	contextMenuItems   []system.MenuItem
	contextMenuHandler func(int)
	quit               bool
	closed             bool
}

// Window is a non-displayed system.Window with a stable DIP client size.
var (
	_ system.Backend                = (*Backend)(nil)
	_ system.Window                 = (*Window)(nil)
	_ system.RendererProvider       = (*Window)(nil)
	_ system.DisplayProvider        = (*Backend)(nil)
	_ system.Clipboard              = (*Backend)(nil)
	_ system.RichClipboardBackend   = (*Backend)(nil)
	_ system.MenuBackend            = (*Backend)(nil)
	_ system.TrayBackend            = (*Backend)(nil)
	_ system.AccessibilityAnnouncer = (*Backend)(nil)
	_ system.NotificationBackend    = (*Backend)(nil)
	_ system.ShellBackend           = (*Backend)(nil)
	_ system.PowerBackend           = (*Backend)(nil)
	_ system.GlobalShortcutBackend  = (*Backend)(nil)
	_ system.ContextMenuBackend     = (*Backend)(nil)
)

// Displays returns a deterministic desktop for headless window placement.
func (b *Backend) Displays() []system.Display {
	scale := float32(1)
	if b != nil {
		b.mu.RLock()
		if b.density > 0 {
			scale = b.density
		}
		b.mu.RUnlock()
	}
	return []system.Display{{
		ID:          "headless-0",
		Bounds:      view.Rect{Right: 1920, Bottom: 1080},
		WorkArea:    view.Rect{Right: 1920, Bottom: 1080},
		ScaleFactor: scale,
		Primary:     true,
	}}
}

// New returns a ready headless backend.
func New() (system.Backend, error) {
	return &Backend{}, nil
}

// EventType is one queued headless interaction.
func (b *Backend) SetMenu([]system.MenuItem, func(int)) {}

// SetTray accepts tray configuration without creating a native system item.
func (b *Backend) SetTray(*system.Tray, func(int)) {}

// PopupContextMenu records the menu and its selected-command handler.
func (b *Backend) PopupContextMenu(
	items []system.MenuItem,
	handler func(id int),
	_, _ float32,
) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	b.contextMenuItems = append([]system.MenuItem(nil), items...)
	b.contextMenuHandler = handler
	b.mu.Unlock()
	return true
}

// Announce records the latest accessibility announcement.
func (b *Backend) Announce(text string, _ view.AccessibilityAnnouncementPriority) bool {
	if b == nil || text == "" {
		return false
	}
	b.mu.Lock()
	b.announcement = text
	b.mu.Unlock()
	return true
}

// ShowNotification records a notification without contacting the desktop.
func (b *Backend) ShowNotification(options system.NotificationOptions) error {
	if b == nil {
		return errNilBackend
	}
	options.Image = append([]byte(nil), options.Image...)
	b.mu.Lock()
	b.notifications = append(b.notifications, options)
	b.mu.Unlock()
	return nil
}

// CloseNotification removes a recorded notification by ID.
func (b *Backend) CloseNotification(id string) error {
	if b == nil {
		return errNilBackend
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.notifications = slices.DeleteFunc(b.notifications, func(notification system.NotificationOptions) bool {
		return notification.ID == id
	})
	return nil
}

// ClearNotifications removes all recorded notifications.
func (b *Backend) ClearNotifications() error {
	if b == nil {
		return errNilBackend
	}
	b.mu.Lock()
	b.notifications = nil
	b.mu.Unlock()
	return nil
}

// SetNotificationClickHandler installs a synthetic click callback.
func (b *Backend) SetNotificationClickHandler(handler func(string)) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	b.notificationClick = handler
	b.mu.Unlock()
	return true
}

// ClickNotification simulates clicking a recorded notification.
func (b *Backend) ClickNotification(id string) {
	if b == nil {
		return
	}
	b.mu.RLock()
	handler := b.notificationClick
	b.mu.RUnlock()
	if handler != nil {
		handler(id)
	}
}

// OpenExternal records a headless shell action.
func (b *Backend) OpenExternal(address string) error {
	return b.recordShell("external:" + address)
}

// OpenPath records a headless shell action.
func (b *Backend) OpenPath(path string) error {
	return b.recordShell("path:" + path)
}

// ShowInFolder records a headless shell action.
func (b *Backend) ShowInFolder(path string) error {
	return b.recordShell("reveal:" + path)
}

// Trash records a headless shell action without deleting.
func (b *Backend) Trash(path string) error {
	return b.recordShell("trash:" + path)
}

// Beep records a headless shell action.
func (b *Backend) Beep() error {
	return b.recordShell("beep")
}

func (b *Backend) recordShell(call string) error {
	if b == nil {
		return errNilBackend
	}
	b.mu.Lock()
	b.shellCalls = append(b.shellCalls, call)
	b.mu.Unlock()
	return nil
}

// LastAnnouncement returns the most recent announcement.
func (b *Backend) LastAnnouncement() string {
	if b == nil {
		return ""
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.announcement
}

// SupportsTransparentWindows reports that virtual windows preserve per-pixel
// alpha, so screenshots and tests can model transparent windows.
func (b *Backend) SupportsTransparentWindows() bool { return true }

// CreateWindow creates a virtual hidden window.
func (b *Backend) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	if b == nil || host == nil {
		return nil, errors.New("goview: invalid headless window")
	}
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, errors.New("goview: invalid headless window size")
	}
	b.mu.RLock()
	fonts := append([]string(nil), b.fallbackFonts...)
	density := b.density
	b.mu.RUnlock()
	if density <= 0 {
		density = 1
	}
	w := &Window{
		host:      host,
		width:     float32(opts.Width),
		height:    float32(opts.Height),
		density:   density,
		title:     opts.Title,
		resizable: opts.Resizable,
		fonts:     fonts,
	}
	b.mu.Lock()
	b.windows = append(b.windows, w)
	b.mu.Unlock()
	return w, nil
}

// Run performs a non-blocking event pass until the virtual windows are idle.
// Wake and Invalidate only mark work; callbacks run here on the Run caller's
// goroutine rather than on whichever goroutine happened to post them.
//
// When configured with Live, queued script requests run first. A script-mode
// run then settles and returns; a live run keeps processing requests from
// other goroutines until the Live queue is closed.
func (b *Backend) Run() error {
	if b == nil {
		return errNilBackend
	}
	b.mu.RLock()
	live := b.live
	liveMode := b.liveMode
	settle := b.settleWait
	b.mu.RUnlock()
	if live != nil {
		return b.runLive(live, liveMode, settle)
	}
	if settle > 0 {
		if err := b.settleFor(settle); err != nil {
			return err
		}
	}
	return b.settle()
}

func (b *Backend) runLive(live *Live, liveMode bool, settle time.Duration) (err error) {
	defer func() {
		if err != nil {
			live.failPending(err)
		}
		live.Finish()
	}()

	requests, closed := live.take()
	if len(requests) > 0 {
		// Paint once before the queue so layout-dependent coordinates work.
		if err := b.settle(); err != nil {
			return err
		}
		if err := b.applyLiveRequests(requests); err != nil {
			return err
		}
	}
	if !liveMode {
		if settle > 0 {
			if err := b.settleFor(settle); err != nil {
				return err
			}
		}
		return b.settle()
	}
	for !closed {
		if _, err := b.pumpOnce(); err != nil {
			return err
		}
		live.wait(2 * time.Millisecond)
		requests, closed = live.take()
		if err := b.applyLiveRequests(requests); err != nil {
			return err
		}
	}
	if settle > 0 {
		if err := b.settleFor(settle); err != nil {
			return err
		}
	}
	return b.settle()
}

func (b *Backend) applyLiveRequests(requests []LiveRequest) error {
	session := &Session{backend: b}
	for _, request := range requests {
		if request.Event != nil {
			if err := b.applyEvent(session, *request.Event); err != nil {
				return err
			}
		}
		if request.OnImage != nil {
			if err := session.Settle(); err != nil {
				request.OnImage(nil, err)
				return err
			}
			frame, err := b.capture(request.CaptureMaxDimension)
			request.OnImage(frame, err)
		}
	}
	return nil
}

func (b *Backend) applyEvent(session *Session, event Event) error {
	switch event.Type {
	case EventMouseMove:
		session.MouseMove(event.X, event.Y)
	case EventMouseLeave:
		session.MouseLeave()
	case EventMouseDown:
		session.MouseDown(event.X, event.Y, event.Button)
	case EventMouseUp:
		session.MouseUp(event.X, event.Y, event.Button)
	case EventMouseWheel:
		session.MouseWheel(event.X, event.Y, event.DeltaX, event.DeltaY)
	case EventKeyDown:
		session.KeyDown(event.Key, event.Rune, event.Shift, event.Ctrl, event.Alt)
	case EventKeyUp:
		session.KeyUp(event.Key, event.Rune, event.Shift, event.Ctrl, event.Alt)
	case EventTextInput:
		session.TextInput(event.Text)
	case EventComposition:
		session.Composition(event.Text, event.Cursor)
	case EventDragEnter:
		session.DragEnter(event.Paths, event.X, event.Y)
	case EventDragOver:
		session.DragOver(event.Paths, event.X, event.Y)
	case EventDragLeave:
		session.DragLeave()
	case EventDrop:
		session.Drop(event.Paths, event.X, event.Y)
	case EventResize:
		session.SetSize(event.Width, event.Height)
	case EventSettle:
		if err := session.Settle(); err != nil {
			return err
		}
	case EventWait:
		if err := session.Wait(event.Duration); err != nil {
			return err
		}
	}
	return nil
}

const maxHeadlessTurns = 4096

// pumpOnce runs one batch of work across all virtual windows and reports
// whether anything was processed.
func (b *Backend) pumpOnce() (bool, error) {
	b.mu.RLock()
	windows := append([]*Window(nil), b.windows...)
	b.mu.RUnlock()

	progressed := false
	for _, w := range windows {
		wake, paint, destroyed := w.takeWork()
		if destroyed || (!wake && !paint) {
			continue
		}
		progressed = true
		_ = wake
		if paint && !w.isDestroyed() {
			width, height := w.paintSize()
			frame, err := newFrameCanvas(width, height, w.density, w.fonts)
			if err != nil {
				return progressed, err
			}
			w.host.Paint(frame)
			w.setFrame(frame.Snapshot())
			frame.Close()
		}
	}
	return progressed, nil
}

// settle processes queued work until it is idle.
func (b *Backend) settle() error {
	for turn := 0; turn < maxHeadlessTurns; turn++ {
		progressed, err := b.pumpOnce()
		if err != nil {
			return err
		}
		if !progressed {
			return nil
		}
	}
	return errors.New("goview: headless event loop did not settle")
}

// settleFor keeps pumping for duration so delayed timers and animation frames
// get a chance to run, then drains immediate work.
func (b *Backend) settleFor(duration time.Duration) error {
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		if _, err := b.pumpOnce(); err != nil {
			return err
		}
		time.Sleep(2 * time.Millisecond)
	}
	return b.settle()
}

// CaptureOptions controls the dimensions of a returned headless frame. Zero
// MaxDimension selects the default of 1200.
func (b *Backend) Quit() {
	if b != nil {
		b.mu.Lock()
		b.quit = true
		b.mu.Unlock()
	}
}

// Close releases backend state.
func (b *Backend) Close() {
	if b != nil {
		b.mu.Lock()
		b.closed = true
		b.windows = nil
		b.mu.Unlock()
	}
}

// IsUIThread reports true because headless window work is pumped synchronously
// on the Run caller's goroutine.
func (b *Backend) IsUIThread() bool {
	return true
}

// GetClipboardText returns the process-local headless clipboard.
func (b *Backend) GetClipboardText() (string, bool) {
	if b == nil {
		return "", false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.clipboard, b.clipboard != ""
}

// SetClipboardText replaces the process-local headless clipboard.
func (b *Backend) SetClipboardText(text string) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	b.clipboard = text
	b.clipboardData = system.ClipboardData{Items: []system.ClipboardItem{{
		MIME: "text/plain",
		Data: []byte(text),
	}}}
	b.mu.Unlock()
	return true
}

// ReadClipboard returns the process-local multi-format clipboard.
func (b *Backend) ReadClipboard(formats []string) (system.ClipboardData, error) {
	if b == nil {
		return system.ClipboardData{}, errNilBackend
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	result := system.ClipboardData{
		Items: make([]system.ClipboardItem, 0, len(b.clipboardData.Items)),
		Files: append([]string(nil), b.clipboardData.Files...),
	}
	requested := make(map[string]bool, len(formats))
	for _, format := range formats {
		requested[format] = true
	}
	for _, item := range b.clipboardData.Items {
		if len(requested) > 0 && !requested[item.MIME] {
			continue
		}
		result.Items = append(result.Items, system.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	if len(requested) > 0 && !requested["text/uri-list"] {
		result.Files = nil
	}
	return result, nil
}

// WriteClipboard replaces the process-local multi-format clipboard.
func (b *Backend) WriteClipboard(data system.ClipboardData) error {
	if b == nil {
		return errNilBackend
	}
	copied := system.ClipboardData{
		Items: make([]system.ClipboardItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	text := ""
	for _, item := range data.Items {
		copied.Items = append(copied.Items, system.ClipboardItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
		if item.MIME == "text/plain" {
			text = string(item.Data)
		}
	}
	b.mu.Lock()
	b.clipboardData = copied
	b.clipboard = text
	b.mu.Unlock()
	return nil
}

// ClearClipboard empties the process-local clipboard.
func (b *Backend) ClearClipboard() error {
	if b == nil {
		return errNilBackend
	}
	b.mu.Lock()
	b.clipboard = ""
	b.clipboardData = system.ClipboardData{}
	b.mu.Unlock()
	return nil
}

// Show makes the virtual window visible and active.
// KeepAwake increments the headless sleep inhibitor count.
func (b *Backend) KeepAwake(string, bool) (func(), error) {
	if b == nil {
		return nil, errNilBackend
	}
	b.mu.Lock()
	b.awakeCount++
	b.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			b.awakeCount--
			b.mu.Unlock()
		})
	}, nil
}

// IsOnBattery returns the configured headless power source.
func (b *Backend) IsOnBattery() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.onBattery
}

// IdleTime returns the configured headless idle duration.
func (b *Backend) IdleTime() time.Duration {
	if b == nil {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.idleTime
}

// SetPowerEventHandler installs a synthetic power callback.
func (b *Backend) SetPowerEventHandler(handler func(system.PowerEvent)) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	b.powerHandler = handler
	b.mu.Unlock()
	return true
}

// EmitPowerEvent simulates a power transition for tests.
func (b *Backend) EmitPowerEvent(event system.PowerEvent) {
	if b == nil {
		return
	}
	b.mu.RLock()
	handler := b.powerHandler
	b.mu.RUnlock()
	if handler != nil {
		handler(event)
	}
}

// RegisterGlobalShortcut records a deterministic shortcut registration.
func (b *Backend) RegisterGlobalShortcut(
	shortcut system.Shortcut,
	handler func(),
) (system.GlobalShortcutHandle, error) {
	if b == nil {
		return nil, errNilBackend
	}
	key := fmt.Sprintf("%t:%t:%t:%t:%s",
		shortcut.Ctrl, shortcut.Shift, shortcut.Alt, shortcut.Command, shortcut.Key)
	b.mu.Lock()
	if b.shortcutHandlers == nil {
		b.shortcutHandlers = make(map[string]func())
	}
	if _, exists := b.shortcutHandlers[key]; exists {
		b.mu.Unlock()
		return nil, errors.New("goview: global shortcut already registered")
	}
	b.shortcutHandlers[key] = handler
	b.mu.Unlock()
	var once sync.Once
	return headlessShortcutHandle(func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.shortcutHandlers, key)
			b.mu.Unlock()
		})
	}), nil
}

// EmitGlobalShortcut invokes a registered shortcut in tests.
func (b *Backend) EmitGlobalShortcut(shortcut system.Shortcut) bool {
	if b == nil {
		return false
	}
	key := fmt.Sprintf("%t:%t:%t:%t:%s",
		shortcut.Ctrl, shortcut.Shift, shortcut.Alt, shortcut.Command, shortcut.Key)
	b.mu.RLock()
	handler := b.shortcutHandlers[key]
	b.mu.RUnlock()
	if handler == nil {
		return false
	}
	handler()
	return true
}

type headlessShortcutHandle func()

func (h headlessShortcutHandle) Close() error {
	h()
	return nil
}
