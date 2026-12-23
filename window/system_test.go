package window

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	publicsystem "github.com/chuccp/go-view/system"
)

func TestNotificationManager(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	notifications := root.ctx.MustGetAdapter[publicsystem.NotificationAdapter]()
	if !notifications.Supported() {
		t.Fatal("fake backend notifications are unsupported")
	}
	var clicked []publicsystem.NotificationEvent
	remove := notifications.OnClick(func(event publicsystem.NotificationEvent) {
		clicked = append(clicked, event)
	})
	if err := notifications.Show(publicsystem.NotificationOptions{
		ID:    "download",
		Group: "downloads",
		Title: "Download complete",
		Body:  "report.pdf",
	}); err != nil {
		t.Fatal(err)
	}
	if len(backend.notifications) != 1 {
		t.Fatalf("notifications = %+v", backend.notifications)
	}
	if backend.notificationClick == nil {
		t.Fatal("notification click handler was not installed")
	}
	backend.notificationClick("download")
	if want := []publicsystem.NotificationEvent{{ID: "download", Group: "downloads"}}; !reflect.DeepEqual(clicked, want) {
		t.Fatalf("clicked = %+v, want %+v", clicked, want)
	}
	remove()
	backend.notificationClick("download")
	if len(clicked) != 1 {
		t.Fatalf("removed listener received event: %+v", clicked)
	}
	if err := notifications.Close("download"); err != nil || len(backend.notifications) != 0 {
		t.Fatalf("close err=%v notifications=%+v", err, backend.notifications)
	}
}

func TestShellManagerValidationAndCalls(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	shell := root.ctx.MustGetAdapter[publicsystem.ShellAdapter]()
	if !shell.Supported() {
		t.Fatal("fake backend shell is unsupported")
	}
	if err := shell.OpenExternal("https://example.com/a"); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(t.TempDir(), "report.txt")
	if err := shell.OpenPath(report); err != nil {
		t.Fatal(err)
	}
	if err := shell.ShowInFolder(report); err != nil {
		t.Fatal(err)
	}
	if err := shell.Trash(report); err != nil {
		t.Fatal(err)
	}
	if err := shell.Beep(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"external:https://example.com/a",
		"path:" + report,
		"reveal:" + report,
		"trash:" + report,
		"beep",
	}
	if !reflect.DeepEqual(backend.shellCalls, want) {
		t.Fatalf("shell calls = %v, want %v", backend.shellCalls, want)
	}
	if err := shell.OpenExternal("file:///etc/passwd"); err == nil {
		t.Fatal("unsupported URL scheme was accepted")
	}
	if err := shell.OpenPath("relative.txt"); err == nil {
		t.Fatal("relative path was accepted")
	}

	var unsupported *publicsystem.ShellManager
	if err := unsupported.Beep(); !errors.Is(err, errAdapterUnsupported) {
		t.Fatalf("nil shell error = %v", err)
	}
}

func TestNotificationManagerCopiesImage(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	image := []byte{1, 2, 3}
	if err := root.ctx.MustGetAdapter[publicsystem.NotificationAdapter]().Show(publicsystem.NotificationOptions{Title: "x", Image: image}); err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	if backend.notifications[0].Image[0] != 1 {
		t.Fatal("notification image was not copied")
	}
}

func TestPowerManagerKeepAwakeAndEvents(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	backend.onBattery = true
	backend.idleTime = 3 * time.Second
	power := root.ctx.MustGetAdapter[publicsystem.PowerAdapter]()
	if !power.Supported() || !power.IsOnBattery() || power.IdleTime() != 3*time.Second {
		t.Fatalf("power supported=%v battery=%v idle=%v",
			power.Supported(), power.IsOnBattery(), power.IdleTime())
	}
	var events []publicsystem.PowerEvent
	remove := power.OnEvent(func(event publicsystem.PowerEvent) { events = append(events, event) })
	backend.powerHandler(publicsystem.PowerSuspend)
	backend.powerHandler(publicsystem.PowerResume)
	if want := []publicsystem.PowerEvent{publicsystem.PowerSuspend, publicsystem.PowerResume}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	remove()
	backend.powerHandler(publicsystem.PowerLock)
	if len(events) != 2 {
		t.Fatalf("removed listener received event: %v", events)
	}

	release, err := power.KeepAwake("export", true)
	if err != nil {
		t.Fatal(err)
	}
	if backend.keepAwakeCount != 1 {
		t.Fatalf("keep awake count = %d", backend.keepAwakeCount)
	}
	release()
	release()
	if backend.keepAwakeCount != 0 {
		t.Fatalf("release was not idempotent: %d", backend.keepAwakeCount)
	}
}

func TestGlobalShortcuts(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	shortcuts := root.ctx.MustGetAdapter[publicsystem.GlobalShortcutAdapter]()
	if !shortcuts.Supported() {
		t.Fatal("global shortcuts are unsupported")
	}
	called := 0
	handle, err := shortcuts.Register(publicsystem.GlobalShortcut{
		Key:   "k",
		Ctrl:  true,
		Shift: true,
	}, func() { called++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(backend.globalShortcuts) != 1 {
		t.Fatalf("registered shortcuts = %v", backend.globalShortcuts)
	}
	for _, handler := range backend.globalShortcuts {
		handler()
	}
	if called != 1 {
		t.Fatalf("shortcut calls = %d", called)
	}
	if _, err := shortcuts.Register(publicsystem.GlobalShortcut{
		Key:   "k",
		Ctrl:  true,
		Shift: true,
	}, func() {}); err == nil {
		t.Fatal("duplicate shortcut was accepted")
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if len(backend.globalShortcuts) != 0 {
		t.Fatalf("shortcut remained after close: %v", backend.globalShortcuts)
	}
	if _, err := shortcuts.Register(publicsystem.GlobalShortcut{Key: "not-a-key"}, func() {}); err == nil {
		t.Fatal("invalid shortcut key was accepted")
	}
}

func TestRichClipboard(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	clipboard := root.ctx.MustGetAdapter[publicsystem.ClipboardAdapter]()
	if !clipboard.Supported() {
		t.Fatal("clipboard is unsupported")
	}
	image := []byte{1, 2, 3}
	file := filepath.Join(t.TempDir(), "a.txt")
	err := clipboard.Write(publicsystem.ClipboardData{
		Items: []publicsystem.ClipboardItem{
			{MIME: "text/plain", Data: []byte("hello")},
			{MIME: "text/html", Data: []byte("<b>hello</b>")},
			{MIME: "image/png", Data: image},
		},
		Files: []string{file},
	})
	if err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	if backend.clipboardData.Items[2].Data[0] != 1 {
		t.Fatal("clipboard data was not copied")
	}
	html, err := clipboard.Read("text/html")
	if err != nil || len(html.Items) != 1 || string(html.Items[0].Data) != "<b>hello</b>" {
		t.Fatalf("HTML = %+v, %v", html, err)
	}
	files, err := clipboard.ReadFiles()
	if err != nil || !reflect.DeepEqual(files, []string{file}) {
		t.Fatalf("files = %v, %v", files, err)
	}
	if err := clipboard.Write(publicsystem.ClipboardData{Items: []publicsystem.ClipboardItem{
		{MIME: "text/plain", Data: []byte("a")},
		{MIME: "text/plain", Data: []byte("b")},
	}}); err == nil {
		t.Fatal("duplicate clipboard MIME was accepted")
	}
	if err := clipboard.WriteFiles("relative.txt"); err == nil {
		t.Fatal("relative clipboard file path was accepted")
	}
}
