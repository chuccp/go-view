package window

import "testing"

func TestStartRootWindowWithOptions(t *testing.T) {
	manager := newTestWindow("manager", nil)
	pet := newTestWindow("pet", nil)
	root, host, backend := newRootCore(t, manager)

	ok := root.ctx.StartRootWindowWithOptions(
		NewIntent(func() Window { return pet }),
		WithTitle("pet"),
		WithSize(240, 240),
		WithTitleBar(TitleBarFrameless),
		WithTransparent(true),
		WithAlwaysOnTop(true),
		WithStateKey("pet-state"),
	)
	if !ok {
		t.Fatal("StartRootWindowWithOptions returned false")
	}
	if pet.ctx == nil || pet.ctx.core == nil {
		t.Fatal("pet root Window was not created")
	}
	if got := len(backend.windows); got != 2 {
		t.Fatalf("native window count = %d, want 2", got)
	}
	opts := backend.opts
	if opts.Title != "pet" || opts.Width != 240 || opts.Height != 240 {
		t.Fatalf("options = %+v, want pet 240x240", opts)
	}
	if !opts.Transparent || !opts.Frameless || !opts.HideTitleBar {
		t.Fatalf("options = %+v, want transparent frameless root", opts)
	}
	if opts.Resizable {
		t.Fatal("pet root unexpectedly resizable")
	}
	if opts.StateKey != "pet-state" {
		t.Fatalf("state key = %q, want pet-state", opts.StateKey)
	}
	native := backend.windows[1]
	if !native.alwaysOnTop {
		t.Fatal("pet root is not always on top")
	}
	if !native.shown {
		t.Fatal("pet root was not shown")
	}
	if got := len(host.rootSnapshot()); got != 2 {
		t.Fatalf("root count = %d, want 2", got)
	}
}

func TestStartRootWindowKeepsSourceDefaults(t *testing.T) {
	manager := newTestWindow("manager", nil)
	second := newTestWindow("second", nil)
	root, _, backend := newRootCore(t, manager) // 400x300, resizable, native title bar

	if !root.ctx.StartRootWindow(NewIntent(func() Window { return second })) {
		t.Fatal("StartRootWindow returned false")
	}
	opts := backend.opts
	if opts.Title != "test" || opts.Width != 400 || opts.Height != 300 {
		t.Fatalf("options = %+v, want inherited title and size", opts)
	}
	if !opts.Resizable || opts.HideTitleBar || opts.Frameless || opts.Transparent {
		t.Fatalf("options = %+v, want inherited native resizable window", opts)
	}
}

func TestStartRootRejectsUnsupportedTransparent(t *testing.T) {
	manager := newTestWindow("manager", nil)
	backend := &fakeBackend{noTransparent: true}
	root, _, _ := newRootCoreWithBackend(t, func() Window { return manager }, backend)
	pet := newTestWindow("pet", nil)

	if root.ctx.StartRootWindowWithOptions(
		NewIntent(func() Window { return pet }),
		WithSize(200, 200), WithTransparent(true),
	) {
		t.Fatal("transparent root was accepted by a backend without support")
	}
	if pet.ctx != nil {
		t.Fatal("pet root was created despite the rejected capability")
	}
	if got := len(backend.windows); got != 1 {
		t.Fatalf("native window count = %d, want 1", got)
	}
}

func TestStartRootWindowNoActivate(t *testing.T) {
	manager := newTestWindow("manager", nil)
	pet := newTestWindow("pet", nil)
	root, _, backend := newRootCore(t, manager)

	if !root.ctx.StartRootWindowWithOptions(
		NewIntent(func() Window { return pet }),
		WithSize(200, 200), WithNoActivate(true),
	) {
		t.Fatal("StartRootWindowWithOptions returned false")
	}
	native := backend.windows[1]
	if !native.shown || !native.shownInactive {
		t.Fatalf("pet shown=%v inactive=%v, want an inactive show", native.shown, native.shownInactive)
	}
	if pet.ctx.core.active {
		t.Fatal("no-activate root became active")
	}
	if root.life.State() != StateActive {
		t.Fatalf("manager state = %v, want active", root.life.State())
	}
}
