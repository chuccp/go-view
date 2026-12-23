package window

import (
	"reflect"
	"testing"

	"github.com/chuccp/go-view/view"
)

// stateWindow records state, configuration and lifecycle behavior. It embeds
// testWindow so it can be used with the standard fake backend helpers.
type stateWindow struct {
	*testWindow
	button           *view.Button
	code             int
	loadedCode       int
	restoredCode     int
	createdWithSaved bool
	configs          []Configuration
}

func newStateWindow(name string, log *[]string) *stateWindow {
	w := &stateWindow{testWindow: newTestWindow(name, log)}
	w.testWindow.onCreate = w.build
	return w
}

func (w *stateWindow) build(ctx *Context, saved *Bundle) {
	w.createdWithSaved = saved != nil
	if saved != nil {
		if code, ok := saved.GetInt("code"); ok {
			w.loadedCode = code
		}
	}
	w.button = view.NewButton(ctx, "button")
	w.button.SetID(view.ID("button"))
	ctx.SetContentView(w.button)
}

func (w *stateWindow) OnSaveInstanceState(out *Bundle) {
	w.record("save")
	out.PutInt("code", w.code)
}

func (w *stateWindow) OnRestoreInstanceState(saved *Bundle) {
	w.record("restore")
	if code, ok := saved.GetInt("code"); ok {
		w.restoredCode = code
	}
}

func (w *stateWindow) OnConfigurationChanged(cfg *Configuration) {
	w.record("config")
	w.configs = append(w.configs, *cfg)
}

func newStateWindowFactory(log *[]string) (func() Window, *[]*stateWindow) {
	var instances []*stateWindow
	factory := func() Window {
		w := newStateWindow("w", log)
		instances = append(instances, w)
		return w
	}
	return factory, &instances
}

func TestRecreateRestoresStateAndFocus(t *testing.T) {
	log := []string{}
	factory, instances := newStateWindowFactory(&log)
	root, _, backend := newRootCoreFactory(t, factory)
	first := (*instances)[0]
	first.button.SetText("saved")
	first.code = 42
	if !first.button.RequestFocus() {
		t.Fatal("button could not take focus")
	}
	native := root.native

	root.ctx.Recreate()

	if len(*instances) != 2 {
		t.Fatalf("instances = %d, want 2", len(*instances))
	}
	second := (*instances)[1]
	if second == first {
		t.Fatal("Recreate reused the old Window instance")
	}
	if root.ctx.Window() != second {
		t.Fatal("Context.Window did not return the new instance")
	}
	if root.destroyed || root.life.State() != StateActive {
		t.Fatalf("destroyed=%v state=%v, want false/active", root.destroyed, root.life.State())
	}
	if root.native != native {
		t.Fatal("Recreate replaced the native window")
	}
	if native.(*fakeNativeWindow).destroyed || len(backend.windows) != 1 {
		t.Fatalf("native destroyed=%v windows=%d, want one live window", native.(*fakeNativeWindow).destroyed, len(backend.windows))
	}
	if !second.createdWithSaved {
		t.Fatal("new OnCreate did not receive saved state")
	}
	if second.loadedCode != 42 || second.restoredCode != 42 {
		t.Fatalf("code loaded=%d restored=%d, want 42", second.loadedCode, second.restoredCode)
	}
	if got := second.button.GetText(); got != "saved" {
		t.Fatalf("button text = %q, want saved", got)
	}
	if !second.button.HasFocus() {
		t.Fatal("focus was not restored by ID")
	}

	want := []string{
		"create", "show", "activate", "focus:true",
		"focus:false", "deactivate", "save", "hide", "destroy",
		"create", "show", "restore", "activate", "focus:true",
	}
	if got := events(log, "w:"); !reflect.DeepEqual(got, want) {
		t.Fatalf("lifecycle log = %v, want %v", got, want)
	}
}

func TestRecreateWhileShownStaysShown(t *testing.T) {
	log := []string{}
	factory, instances := newStateWindowFactory(&log)
	root, _, _ := newRootCoreFactory(t, factory)
	first := (*instances)[0]
	if !first.button.RequestFocus() {
		t.Fatal("button could not take focus")
	}
	root.handleActivate(false)
	if root.life.State() != StateShown {
		t.Fatalf("state = %v, want shown", root.life.State())
	}

	root.ctx.Recreate()

	second := (*instances)[1]
	if root.life.State() != StateShown {
		t.Fatalf("state = %v, want shown", root.life.State())
	}
	if !second.button.HasFocus() {
		t.Fatal("focus was not restored")
	}
	got := events(log, "w:")
	for i, event := range got {
		if i > 0 && event == "activate" && i > indexOf(got, "deactivate") {
			t.Fatalf("Recreate while Shown inserted an activate: %v", got)
		}
	}
	tail := got[len(got)-6:]
	want := []string{"save", "hide", "destroy", "create", "show", "restore"}
	if !reflect.DeepEqual(tail, want) {
		t.Fatalf("tail = %v, want %v (full %v)", tail, want, got)
	}
}

func TestRecreateWhileHiddenStartsOnShow(t *testing.T) {
	log := []string{}
	factory, instances := newStateWindowFactory(&log)
	root, _, _ := newRootCoreFactory(t, factory)
	first := (*instances)[0]
	first.code = 7
	first.button.SetText("hidden state")
	root.handleVisible(false)
	if root.life.State() != StateCreated {
		t.Fatalf("state = %v, want created", root.life.State())
	}

	root.ctx.Recreate()

	second := (*instances)[1]
	if root.life.State() != StateCreated || root.visible {
		t.Fatalf("state=%v visible=%v, want created/hidden", root.life.State(), root.visible)
	}
	if second.loadedCode != 7 {
		t.Fatalf("loaded code = %d, want 7", second.loadedCode)
	}
	if got := second.button.GetText(); got != "hidden state" {
		t.Fatalf("view state not restored while hidden: %q", got)
	}
	if second.restoredCode != 0 {
		t.Fatalf("OnRestoreInstanceState ran while hidden: %d", second.restoredCode)
	}
	before := len(events(log, "w:"))

	root.handleVisible(true)
	root.handleActivate(true)
	if root.life.State() != StateActive {
		t.Fatalf("state = %v, want active", root.life.State())
	}
	if second.restoredCode != 7 {
		t.Fatalf("restored code after show = %d, want 7", second.restoredCode)
	}
	after := events(log, "w:")[before:]
	if want := []string{"show", "restore", "activate", "focus:true"}; !reflect.DeepEqual(after, want) {
		t.Fatalf("show log = %v, want %v", after, want)
	}
}

func TestLifecycleObserverClearedByRecreate(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	root, _, _ := newRootCore(t, w)

	var observed []LifecycleEvent
	root.life.AddObserver(LifecycleObserverFunc(func(event LifecycleEvent) {
		observed = append(observed, event)
	}))
	root.ctx.Recreate()

	want := []LifecycleEvent{EventCreate, EventShow, EventActivate, EventDeactivate, EventHide, EventDestroy}
	if !reflect.DeepEqual(observed, want) {
		t.Fatalf("observed = %v, want %v", observed, want)
	}
}

func TestConfigurationChangesInPlace(t *testing.T) {
	log := []string{}
	w := newStateWindow("w", &log)
	root, _, _ := newRootCore(t, w)
	if len(w.configs) != 0 {
		t.Fatalf("initial configuration callbacks = %v", w.configs)
	}

	root.handleResize(500, 400, 1.5)
	if len(w.configs) != 1 {
		t.Fatalf("config callbacks = %d, want 1", len(w.configs))
	}
	cfg := w.configs[0]
	if cfg.Width != 500 || cfg.Height != 400 || cfg.Density != 1.5 || cfg.Dark {
		t.Fatalf("configuration = %+v", cfg)
	}
	root.handleResize(500, 400, 1.5)
	if len(w.configs) != 1 {
		t.Fatalf("unchanged resize produced another callback: %v", w.configs)
	}
	root.handleResize(500, 400, 2)
	if len(w.configs) != 2 || w.configs[1].Density != 2 {
		t.Fatalf("DPI-only change not reported: %v", w.configs)
	}

	root.ctx.GetWindow().SetLocale("zh-CN")
	if len(w.configs) != 3 || w.configs[2].Locale != "zh-CN" {
		t.Fatalf("locale change not reported: %v", w.configs)
	}
	if got := root.ctx.GetWindow().Locale(); got != "zh-CN" {
		t.Fatalf("WindowController.Locale = %q", got)
	}
	root.ctx.GetWindow().SetTheme(view.DarkTheme())
	if len(w.configs) != 4 || !w.configs[3].Dark {
		t.Fatalf("theme change not reported: %v", w.configs)
	}
	if !root.ctx.GetWindow().Theme().Dark {
		t.Fatal("WindowController.Theme did not return the explicit dark theme")
	}
	if root.life.State() != StateActive {
		t.Fatalf("state = %v, want active", root.life.State())
	}
	if got := events(log, "w:"); !reflect.DeepEqual(got, []string{"create", "show", "activate", "focus:true", "config", "config", "config", "config"}) {
		t.Fatalf("log = %v", got)
	}
}

func TestWindowResizeRequestsFullRepaint(t *testing.T) {
	root, _, _ := newRootCore(t, newStateWindow("resize", new([]string)))
	before := root.native.(*fakeNativeWindow).invalidateCount
	root.handleResize(640, 480, 1)
	after := root.native.(*fakeNativeWindow).invalidateCount
	if after <= before {
		t.Fatal("window resize did not request a native full repaint")
	}
}

func TestConfigurationChangeQueuedWhileHidden(t *testing.T) {
	log := []string{}
	w := newStateWindow("w", &log)
	root, _, _ := newRootCore(t, w)
	root.handleVisible(false)
	if len(w.configs) != 0 {
		t.Fatalf("configuration callback while stopping: %v", w.configs)
	}

	root.handleResize(520, 420, 1.25)
	if len(w.configs) != 0 {
		t.Fatalf("configuration callback while hidden: %v", w.configs)
	}
	root.handleVisible(true)
	if len(w.configs) != 1 {
		t.Fatalf("queued configuration callback = %d, want 1", len(w.configs))
	}
	cfg := w.configs[0]
	if cfg.Width != 520 || cfg.Height != 420 || cfg.Density != 1.25 {
		t.Fatalf("queued configuration = %+v", cfg)
	}
	got := events(log, "w:")
	if !containsSequence(got, "show", "config") {
		t.Fatalf("log = %v, want show before config", got)
	}
}

func TestConfigurationPerWindow(t *testing.T) {
	log := []string{}
	parent := newStateWindow("parent", &log)
	root, _, _ := newRootCore(t, parent)
	parent.ctx.GetWindow().SetLocale("fr-FR").SetTheme(view.DarkTheme())

	child := newStateWindow("child", &log)
	if !root.ctx.StartWindow(NewIntent(func() Window { return child })) {
		t.Fatal("StartWindow returned false")
	}
	childCore := child.ctx.core
	if cfg := child.ctx.Configuration(); !cfg.Dark || cfg.Locale != "fr-FR" {
		t.Fatalf("child configuration = %+v, want inherited dark/fr-FR", cfg)
	}

	root.handleResize(410, 210, 1.5)
	childCore.handleResize(321, 123, 2)
	if len(parent.configs) == 0 || parent.configs[len(parent.configs)-1].Density != 1.5 {
		t.Fatalf("parent configs = %v", parent.configs)
	}
	if len(child.configs) == 0 {
		t.Fatal("child got no configuration callback")
	}
	last := child.configs[len(child.configs)-1]
	if last.Width != 321 || last.Height != 123 || last.Density != 2 {
		t.Fatalf("child config = %+v, want 321x123 @2", last)
	}
}

func TestSystemThemeFollowAndExplicitOverride(t *testing.T) {
	backend := &fakeBackend{dark: true}
	factory, instances := newStateWindowFactory(nil)
	root, _, _ := newRootCoreWithBackend(t, factory, backend)
	w := (*instances)[0]
	if !root.ctx.Theme().Dark {
		t.Fatal("initial auto theme did not follow system dark mode")
	}

	root.handleSystemThemeChanged(false)
	if root.ctx.Theme().Dark {
		t.Fatal("system light change was not applied")
	}
	if len(w.configs) != 1 || w.configs[0].Dark {
		t.Fatalf("system theme configs = %v", w.configs)
	}

	root.ctx.GetWindow().SetTheme(view.DarkTheme())
	root.handleSystemThemeChanged(false)
	if !root.ctx.Theme().Dark {
		t.Fatal("explicit theme was overridden by the system")
	}
}

func indexOf(list []string, want string) int {
	for i, value := range list {
		if value == want {
			return i
		}
	}
	return -1
}

func containsEvent(list []string, want string) bool {
	return indexOf(list, want) >= 0
}

func containsSequence(list []string, first, second string) bool {
	i := indexOf(list, first)
	return i >= 0 && indexOf(list[i+1:], second) >= 0
}
