package headless

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func newTestBackend(t *testing.T) *Backend {
	t.Helper()
	backend, err := New()
	if err != nil {
		t.Fatal(err)
	}
	headless, ok := backend.(*Backend)
	if !ok {
		t.Fatalf("New returned %T", backend)
	}
	return headless
}

func TestBackendClipboard(t *testing.T) {
	b := newTestBackend(t)
	if _, ok := b.GetClipboardText(); ok {
		t.Fatal("empty clipboard reported text")
	}
	if !b.SetClipboardText("hello") {
		t.Fatal("SetClipboardText failed")
	}
	if text, ok := b.GetClipboardText(); !ok || text != "hello" {
		t.Fatalf("clipboard = %q, %v", text, ok)
	}
	image := []byte{1, 2, 3}
	data := system.ClipboardData{
		Items: []system.ClipboardItem{
			{MIME: "text/plain", Data: []byte("hello")},
			{MIME: "image/png", Data: image},
		},
		Files: []string{"/tmp/a"},
	}
	if err := b.WriteClipboard(data); err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	item, err := b.ReadClipboard([]string{"image/png"})
	if err != nil || len(item.Items) != 1 || item.Items[0].Data[0] != 1 || item.Files != nil {
		t.Fatalf("image read = %+v, %v", item, err)
	}
	all, err := b.ReadClipboard(nil)
	if err != nil || len(all.Items) != 2 || !reflect.DeepEqual(all.Files, []string{"/tmp/a"}) {
		t.Fatalf("clipboard read = %+v, %v", all, err)
	}
	if err := b.ClearClipboard(); err != nil {
		t.Fatal(err)
	}
	if text, ok := b.GetClipboardText(); ok || text != "" {
		t.Fatalf("cleared clipboard = %q, %v", text, ok)
	}
}

func TestBackendNotifications(t *testing.T) {
	b := newTestBackend(t)
	clicked := ""
	if !b.SetNotificationClickHandler(func(id string) { clicked = id }) {
		t.Fatal("SetNotificationClickHandler failed")
	}
	image := []byte{1, 2, 3}
	if err := b.ShowNotification(system.NotificationOptions{ID: "a", Title: "one", Image: image}); err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	if err := b.ShowNotification(system.NotificationOptions{ID: "b", Title: "two"}); err != nil {
		t.Fatal(err)
	}
	b.mu.RLock()
	shown := append([]system.NotificationOptions(nil), b.notifications...)
	b.mu.RUnlock()
	if len(shown) != 2 || shown[0].Image[0] != 1 {
		t.Fatalf("notifications = %+v", shown)
	}
	b.ClickNotification("a")
	if clicked != "a" {
		t.Fatalf("clicked = %q", clicked)
	}
	if err := b.CloseNotification("a"); err != nil {
		t.Fatal(err)
	}
	b.mu.RLock()
	count := len(b.notifications)
	b.mu.RUnlock()
	if count != 1 {
		t.Fatalf("notifications after close = %d", count)
	}
	if err := b.ClearNotifications(); err != nil {
		t.Fatal(err)
	}
	b.mu.RLock()
	count = len(b.notifications)
	b.mu.RUnlock()
	if count != 0 {
		t.Fatalf("notifications after clear = %d", count)
	}
}

func TestBackendShellAndAnnounce(t *testing.T) {
	b := newTestBackend(t)
	for _, call := range []func() error{
		func() error { return b.OpenExternal("https://example.com") },
		func() error { return b.OpenPath("/tmp/a") },
		func() error { return b.ShowInFolder("/tmp/a") },
		func() error { return b.Trash("/tmp/a") },
		b.Beep,
	} {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	b.mu.RLock()
	calls := append([]string(nil), b.shellCalls...)
	b.mu.RUnlock()
	want := []string{"external:https://example.com", "path:/tmp/a", "reveal:/tmp/a", "trash:/tmp/a", "beep"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("shell calls = %v, want %v", calls, want)
	}
	if !b.Announce("ready", view.AccessibilityAnnouncementPolite) {
		t.Fatal("Announce failed")
	}
	if b.LastAnnouncement() != "ready" {
		t.Fatalf("announcement = %q", b.LastAnnouncement())
	}
}

func TestBackendPowerAndShortcuts(t *testing.T) {
	b := newTestBackend(t)
	release, err := b.KeepAwake("test", false)
	if err != nil {
		t.Fatal(err)
	}
	b.mu.RLock()
	awake := b.awakeCount
	b.mu.RUnlock()
	if awake != 1 {
		t.Fatalf("awake count = %d", awake)
	}
	release()
	release()
	b.mu.RLock()
	awake = b.awakeCount
	b.mu.RUnlock()
	if awake != 0 {
		t.Fatalf("released awake count = %d", awake)
	}

	var events []system.PowerEvent
	if !b.SetPowerEventHandler(func(event system.PowerEvent) { events = append(events, event) }) {
		t.Fatal("SetPowerEventHandler failed")
	}
	b.EmitPowerEvent(system.PowerEventSuspend)
	b.EmitPowerEvent(system.PowerEventResume)
	if want := []system.PowerEvent{system.PowerEventSuspend, system.PowerEventResume}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	b.mu.Lock()
	b.onBattery = true
	b.idleTime = 3 * time.Second
	b.mu.Unlock()
	if !b.IsOnBattery() || b.IdleTime() != 3*time.Second {
		t.Fatalf("power state = %v/%v", b.IsOnBattery(), b.IdleTime())
	}

	shortcut := system.Shortcut{Key: "k", Ctrl: true}
	called := 0
	handle, err := b.RegisterGlobalShortcut(shortcut, func() { called++ })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.RegisterGlobalShortcut(shortcut, func() {}); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if !b.EmitGlobalShortcut(shortcut) || called != 1 {
		t.Fatalf("shortcut called = %d", called)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if b.EmitGlobalShortcut(shortcut) {
		t.Fatal("closed shortcut was emitted")
	}
}

func TestBackendNilSafety(t *testing.T) {
	var b *Backend
	if _, ok := b.GetClipboardText(); ok {
		t.Fatal("nil backend reported clipboard text")
	}
	if b.SetClipboardText("x") {
		t.Fatal("nil backend accepted clipboard text")
	}
	if _, err := b.ReadClipboard(nil); !errors.Is(err, errNilBackend) {
		t.Fatalf("ReadClipboard error = %v", err)
	}
	if err := b.WriteClipboard(system.ClipboardData{}); !errors.Is(err, errNilBackend) {
		t.Fatalf("WriteClipboard error = %v", err)
	}
	if b.Announce("", view.AccessibilityAnnouncementPolite) {
		t.Fatal("nil backend announced")
	}
}
