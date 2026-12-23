package system

import (
	"errors"
	"testing"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

type fakeShortcutBackend struct {
	supported   bool
	uiThread    bool
	shortcuts   []GlobalShortcut
	handlers    []func()
	closed      int
	registerErr error
}

func (b *fakeShortcutBackend) Supported() bool { return b.supported }

func (b *fakeShortcutBackend) IsUIThread() bool { return b.uiThread }

func (b *fakeShortcutBackend) RegisterGlobalShortcut(
	shortcut GlobalShortcut,
	handler func(),
) (ShortcutHandle, error) {
	if b.registerErr != nil {
		return nil, b.registerErr
	}
	b.shortcuts = append(b.shortcuts, shortcut)
	b.handlers = append(b.handlers, handler)
	return fakeShortcutHandle(func() { b.closed++ }), nil
}

type fakeShortcutHandle func()

func (h fakeShortcutHandle) Close() error {
	h()
	return nil
}

func TestGlobalShortcutManagerStateAndEvents(t *testing.T) {
	backend := &fakeShortcutBackend{supported: true, uiThread: true}
	manager := NewGlobalShortcutManager(backend)
	if !manager.Supported() {
		t.Fatal("shortcut backend was not supported")
	}
	called := 0
	handle, err := manager.Register(GlobalShortcut{Key: "f1", Ctrl: true}, func() {
		called++
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(backend.shortcuts) != 1 || backend.shortcuts[0].Key != "F1" || !backend.shortcuts[0].Ctrl {
		t.Fatalf("shortcuts = %+v", backend.shortcuts)
	}
	backend.handlers[0]()
	if called != 1 {
		t.Fatalf("handler calls = %d", called)
	}
	handle.Close()
	handle.Close()
	if backend.closed != 1 {
		t.Fatalf("close count = %d", backend.closed)
	}
}

func TestGlobalShortcutManagerValidationAndOrdering(t *testing.T) {
	if _, err := NewGlobalShortcutManager(nil).Register(GlobalShortcut{Key: "k"}, func() {}); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("nil backend error = %v", err)
	}
	offThread := &fakeShortcutBackend{supported: false, uiThread: false}
	if _, err := NewGlobalShortcutManager(offThread).Register(GlobalShortcut{Key: "k"}, func() {}); !errors.Is(err, internalsystem.ErrAdapterUIThread) {
		t.Fatalf("off-thread error = %v", err)
	}
	if len(offThread.shortcuts) != 0 {
		t.Fatal("off-thread registration reached the backend")
	}
	unsupported := &fakeShortcutBackend{supported: false, uiThread: true}
	if _, err := NewGlobalShortcutManager(unsupported).Register(GlobalShortcut{Key: "k"}, func() {}); !errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("unsupported error = %v", err)
	}
	if _, err := NewGlobalShortcutManager(unsupported).Register(GlobalShortcut{Key: "k"}, nil); err == nil || errors.Is(err, internalsystem.ErrAdapterUnsupported) {
		t.Fatalf("nil handler error = %v", err)
	}
	if _, err := NewGlobalShortcutManager(&fakeShortcutBackend{supported: true, uiThread: true}).Register(GlobalShortcut{Key: "not-a-key"}, func() {}); err == nil {
		t.Fatal("invalid shortcut key was accepted")
	}
	wantErr := errors.New("backend failed")
	failing := &fakeShortcutBackend{supported: true, uiThread: true, registerErr: wantErr}
	if _, err := NewGlobalShortcutManager(failing).Register(GlobalShortcut{Key: "k"}, func() {}); !errors.Is(err, wantErr) {
		t.Fatalf("backend error = %v", err)
	}
}
