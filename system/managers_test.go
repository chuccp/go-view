package system

import (
	"errors"
	"reflect"
	"testing"

	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type fakeNotificationBackend struct {
	supported bool
	uiThread  bool
	shown     []NotificationOptions
	click     func(string)
	closed    []string
	cleared   int
}

func (b *fakeNotificationBackend) Supported() bool { return b.supported }

func (b *fakeNotificationBackend) IsUIThread() bool { return b.uiThread }

func (b *fakeNotificationBackend) ShowNotification(options NotificationOptions) error {
	b.shown = append(b.shown, options)
	return nil
}

func (b *fakeNotificationBackend) CloseNotification(id string) error {
	b.closed = append(b.closed, id)
	return nil
}

func (b *fakeNotificationBackend) ClearNotifications() error {
	b.cleared++
	return nil
}

func (b *fakeNotificationBackend) SetNotificationClickHandler(handler func(string)) bool {
	b.click = handler
	return true
}

func TestNotificationManagerShowAndClick(t *testing.T) {
	backend := &fakeNotificationBackend{supported: true, uiThread: true}
	manager := NewNotificationManager(backend)
	if !manager.Supported() {
		t.Fatal("notification backend was not supported")
	}
	var events []NotificationEvent
	cancel := manager.OnClick(func(event NotificationEvent) {
		events = append(events, event)
	})
	image := []byte{1, 2, 3}
	if err := manager.Show(NotificationOptions{
		ID:    "download",
		Group: "downloads",
		Title: "done",
		Image: image,
	}); err != nil {
		t.Fatal(err)
	}
	image[0] = 99
	if len(backend.shown) != 1 || backend.shown[0].Image[0] != 1 {
		t.Fatalf("shown = %+v", backend.shown)
	}
	backend.click("download")
	if want := []NotificationEvent{{ID: "download", Group: "downloads"}}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
	cancel()
	backend.click("download")
	if len(events) != 1 {
		t.Fatalf("canceled listener received event: %+v", events)
	}
	if err := manager.Close("download"); err != nil || len(backend.closed) != 1 {
		t.Fatalf("close err=%v closed=%v", err, backend.closed)
	}
	if err := manager.Clear(); err != nil || backend.cleared != 1 {
		t.Fatalf("clear err=%v count=%d", err, backend.cleared)
	}
}

func TestNotificationManagerOrdering(t *testing.T) {
	unsupported := &fakeNotificationBackend{supported: false, uiThread: true}
	manager := NewNotificationManager(unsupported)
	if manager.Supported() {
		t.Fatal("unsupported backend reported support")
	}
	if err := manager.Show(NotificationOptions{Title: "x"}); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("Show error = %v", err)
	}
	offThread := &fakeNotificationBackend{supported: false, uiThread: false}
	if err := NewNotificationManager(offThread).Show(NotificationOptions{Title: "x"}); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("off-thread Show error = %v", err)
	}
}

type fakeShellBackend struct {
	supported bool
	uiThread  bool
	calls     []string
}

func (b *fakeShellBackend) Supported() bool { return b.supported }

func (b *fakeShellBackend) IsUIThread() bool { return b.uiThread }

func (b *fakeShellBackend) OpenExternal(address string) error {
	b.calls = append(b.calls, "external:"+address)
	return nil
}

func (b *fakeShellBackend) OpenPath(path string) error {
	b.calls = append(b.calls, "path:"+path)
	return nil
}

func (b *fakeShellBackend) ShowInFolder(path string) error {
	b.calls = append(b.calls, "reveal:"+path)
	return nil
}

func (b *fakeShellBackend) Trash(path string) error {
	b.calls = append(b.calls, "trash:"+path)
	return nil
}

func (b *fakeShellBackend) Beep() error {
	b.calls = append(b.calls, "beep")
	return nil
}

func TestShellManagerValidation(t *testing.T) {
	backend := &fakeShellBackend{supported: true, uiThread: true}
	manager := NewShellManager(backend)
	if !manager.Supported() {
		t.Fatal("shell backend was not supported")
	}
	if err := manager.OpenExternal("https://example.com/a"); err != nil {
		t.Fatal(err)
	}
	if err := manager.OpenExternal("file:///etc/passwd"); err == nil {
		t.Fatal("unsupported URL scheme was accepted")
	}
	if err := manager.OpenPath("relative.txt"); err == nil {
		t.Fatal("relative path was accepted")
	}
	if got := backend.calls; !reflect.DeepEqual(got, []string{"external:https://example.com/a"}) {
		t.Fatalf("calls = %v", got)
	}
	unsupported := NewShellManager(&fakeShellBackend{supported: false, uiThread: false})
	if err := unsupported.Beep(); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("off-thread Beep error = %v", err)
	}
	offThread := NewShellManager(&fakeShellBackend{supported: true, uiThread: false})
	if err := offThread.Beep(); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("off-thread Beep error = %v", err)
	}
}

type fakeDisplayProvider struct {
	displays []Display
}

func (p *fakeDisplayProvider) Displays() []Display { return p.displays }

func TestScreenManagerSelection(t *testing.T) {
	displays := []Display{
		{WorkArea: view.Rect{Right: 100, Bottom: 100}},
		{Primary: true, WorkArea: view.Rect{Left: 100, Right: 200, Bottom: 100}},
	}
	manager := NewScreenManager(&fakeDisplayProvider{displays: displays})
	if !manager.Supported() || len(manager.Displays()) != 2 {
		t.Fatalf("screen manager = supported:%v displays:%v", manager.Supported(), manager.Displays())
	}
	if primary, ok := manager.Primary(); !ok || !primary.Primary {
		t.Fatalf("primary = %+v, %v", primary, ok)
	}
	nearest, ok := manager.Nearest(view.Rect{Left: 190, Top: 10, Right: 195, Bottom: 20})
	if !ok || nearest.WorkArea.Left != 100 {
		t.Fatalf("nearest = %+v, %v", nearest, ok)
	}
	snapshot := manager.Displays()
	snapshot[0].WorkArea.Left = 999
	if displays[0].WorkArea.Left == 999 {
		t.Fatal("Displays did not return an independent slice")
	}
}
