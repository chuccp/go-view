package window

import (
	"reflect"
	"testing"

	"github.com/chuccp/go-view/internal/system"
)

func startChild(t *testing.T, parent *windowCore, child *testWindow, options ...Option) {
	t.Helper()
	if !parent.ctx.StartWindow(NewIntent(func() Window { return child }), options...) {
		t.Fatal("StartWindow returned false")
	}
	if child.ctx == nil || child.ctx.core == nil {
		t.Fatal("child Window was not created")
	}
}

func (w *fakeNativeWindow) SetWindowModal(parent system.Window, modal bool) bool {
	w.modal = modal
	if modal {
		w.modalParent = parent
	} else {
		w.modalParent = nil
	}
	return true
}

func TestModalChildBlocksAndRestoresParent(t *testing.T) {
	parent := newTestWindow("parent", nil)
	child := newTestWindow("dialog", nil)
	root, _, _ := newRootCore(t, parent)

	startChild(t, root, child, WithModal(true))
	childCore := child.ctx.core
	childNative := childCore.native.(*fakeNativeWindow)
	if !childCore.modal || !childNative.modal || childNative.modalParent == nil {
		t.Fatalf("modal child state = %+v", childNative)
	}
	if root.life.State() != StateShown {
		t.Fatalf("parent state = %v, want shown behind modal child", root.life.State())
	}

	child.ctx.Finish()
	if childNative.modal || childNative.modalParent != nil {
		t.Fatalf("modal state remained after close: %+v", childNative)
	}
	if root.life.State() != StateActive {
		t.Fatalf("parent state = %v, want active after modal close", root.life.State())
	}
}

func TestModalRejectsHideParentCombination(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("parent", nil))
	child := newTestWindow("dialog", nil)
	accepted := root.ctx.StartWindow(
		NewIntent(func() Window { return child }),
		WithModal(true), WithHideParent(true),
	)
	if accepted || child.ctx != nil {
		t.Fatal("Modal + HideParent request was accepted")
	}
}

func TestStartWindowKeepsParentVisible(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child := newTestWindow("child", &log)
	root, _, backend := newRootCore(t, parent)

	startChild(t, root, child)
	childCore := child.ctx.core

	if len(backend.windows) != 2 {
		t.Fatalf("native window count = %d, want 2", len(backend.windows))
	}
	if backend.opts.Parent == nil || !backend.opts.Cascade {
		t.Fatalf("child options = %+v, want Parent and Cascade", backend.opts)
	}
	if !root.visible || root.life.State() != StateShown {
		t.Fatalf("parent visible=%v state=%v, want visible shown", root.visible, root.life.State())
	}
	if got := childCore.life.State(); got != StateActive {
		t.Fatalf("child state = %v, want active", got)
	}
	if want := []string{"create", "show", "activate", "focus:true"}; !reflect.DeepEqual(events(log, "child:"), want) {
		t.Fatalf("child log = %v", events(log, "child:"))
	}

	child.ctx.Finish()
	if !childCore.destroyed {
		t.Fatal("child was not destroyed")
	}
	if root.life.State() != StateActive {
		t.Fatalf("parent state = %v, want active", root.life.State())
	}
	if !root.visible || !root.native.(*fakeNativeWindow).shown {
		t.Fatal("parent was hidden while opening a default child")
	}
	got := events(log, "parent:")
	tail := got[len(got)-2:]
	if want := []string{"activate", "focus:true"}; !reflect.DeepEqual(tail, want) {
		t.Fatalf("parent tail = %v, want %v (full %v)", tail, want, got)
	}
}

func TestHideParentRestoresOnLastChild(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child1 := newTestWindow("child1", &log)
	child2 := newTestWindow("child2", &log)
	root, _, _ := newRootCore(t, parent)

	startChild(t, root, child1, WithHideParent(true))
	if root.visible || root.life.State() != StateCreated {
		t.Fatalf("parent visible=%v state=%v, want hidden created", root.visible, root.life.State())
	}
	if !root.hiddenByChild || root.hideRefs != 1 {
		t.Fatalf("hiddenByChild=%v hideRefs=%d, want true/1", root.hiddenByChild, root.hideRefs)
	}
	if root.native.(*fakeNativeWindow).shown {
		t.Fatal("native parent was not hidden")
	}

	startChild(t, root, child2, WithHideParent(true))
	if root.hideRefs != 2 {
		t.Fatalf("hideRefs = %d, want 2", root.hideRefs)
	}
	child1Core := child1.ctx.core
	child1Core.finish()
	if child1Core.destroyed != true {
		t.Fatal("child1 was not destroyed")
	}
	if root.visible || root.life.State() != StateCreated {
		t.Fatalf("parent restored too early: visible=%v state=%v", root.visible, root.life.State())
	}
	if root.hideRefs != 1 {
		t.Fatalf("hideRefs after child1 = %d, want 1", root.hideRefs)
	}

	child2.ctx.Finish()
	if !root.visible || root.life.State() != StateActive {
		t.Fatalf("parent visible=%v state=%v, want restored active", root.visible, root.life.State())
	}
	if root.hideRefs != 0 || root.hiddenByChild {
		t.Fatalf("hideRefs=%d hiddenByChild=%v, want 0/false", root.hideRefs, root.hiddenByChild)
	}
	got := events(log, "parent:")
	tail := got[len(got)-3:]
	if want := []string{"show", "activate", "focus:true"}; !reflect.DeepEqual(tail, want) {
		t.Fatalf("parent tail = %v, want %v (full %v)", tail, want, got)
	}
}

func TestResultDeliveredBeforeParentActivate(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child := newTestWindow("child", &log)
	root, _, _ := newRootCore(t, parent)

	var got *Result
	if !root.ctx.StartWindowForResult(NewIntent(func() Window { return child }), func(result *Result) {
		got = result
		log = append(log, "parent:result")
	}) {
		t.Fatal("StartWindowForResult returned false")
	}
	data := NewIntent(nil).PutString("item", "picked")
	child.ctx.SetResult(ResultOK, data)
	child.ctx.Finish()

	if got == nil || got.Code != ResultOK {
		t.Fatalf("result = %+v, want OK", got)
	}
	if item, ok := got.Data.GetString("item"); !ok || item != "picked" {
		t.Fatalf("result item = %q, %v", item, ok)
	}
	gotLog := events(log, "parent:")
	resultAt, activateAt := -1, -1
	for i, event := range gotLog {
		switch event {
		case "result":
			resultAt = i
		case "activate":
			if i > resultAt && resultAt >= 0 {
				activateAt = i
			}
		}
	}
	if resultAt < 0 || activateAt < 0 || resultAt > activateAt {
		t.Fatalf("parent log = %v, want result before activate", gotLog)
	}
}

func TestResultDefaultsToCanceled(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child := newTestWindow("child", &log)
	root, _, _ := newRootCore(t, parent)

	var got *Result
	if !root.ctx.StartWindowForResult(NewIntent(func() Window { return child }), func(result *Result) {
		got = result
	}) {
		t.Fatal("StartWindowForResult returned false")
	}
	child.ctx.Finish()

	if got == nil {
		t.Fatal("result callback was not called")
	}
	if got.Code != ResultCanceled {
		t.Fatalf("code = %d, want canceled", got.Code)
	}
	if got.Data == nil {
		t.Fatal("default Data is nil, want an empty Intent")
	}
	if got.Data.Extras != nil && got.Data.Extras.Len() != 0 {
		t.Fatalf("default data extras = %v, want empty", got.Data.Extras)
	}
}

func TestResultQueuedWhileParentHidden(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	first := newTestWindow("first", &log)
	second := newTestWindow("second", &log)
	root, _, _ := newRootCore(t, parent)

	startChild(t, root, first, WithHideParent(true))
	firstCore := first.ctx.core
	if firstCore.life.State() != StateActive {
		t.Fatalf("first state = %v", firstCore.life.State())
	}

	var got *Result
	if !first.ctx.StartWindowForResult(NewIntent(func() Window { return second }), func(result *Result) {
		got = result
		log = append(log, "first:result")
	}, WithHideParent(true)) {
		t.Fatal("StartWindowForResult returned false")
	}
	if firstCore.visible || firstCore.life.State() != StateCreated {
		t.Fatalf("first visible=%v state=%v, want hidden created", firstCore.visible, firstCore.life.State())
	}

	second.ctx.SetResult(ResultFirstUser+7, NewIntent(nil))
	second.ctx.Finish()

	if got == nil || got.Code != ResultFirstUser+7 {
		t.Fatalf("result = %+v, want user code", got)
	}
	if !firstCore.visible || firstCore.life.State() != StateActive {
		t.Fatalf("first visible=%v state=%v, want active", firstCore.visible, firstCore.life.State())
	}
	firstLog := events(log, "first:")
	resultAt, activateAt := -1, -1
	for i, event := range firstLog {
		if event == "result" {
			resultAt = i
		}
		if event == "activate" && resultAt >= 0 && activateAt < 0 {
			activateAt = i
		}
	}
	if resultAt < 0 || activateAt < 0 {
		t.Fatalf("first log = %v, want result and activate", firstLog)
	}
	if resultAt > activateAt {
		t.Fatalf("first log = %v, want result before activate", firstLog)
	}
}

func TestNamedWindowTarget(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child := newTestWindow("child", &log)
	root, host, _ := newRootCore(t, parent)
	host.registry["detail"] = func() Window { return child }

	if root.ctx.StartWindow(NewTargetIntent("detail")) != true {
		t.Fatal("StartWindow with named target returned false")
	}
	if child.ctx == nil {
		t.Fatal("named Window was not created")
	}
	child.ctx.Finish()

	if root.ctx.StartWindow(NewIntentFor("missing")) {
		t.Fatal("StartWindow with unknown target returned true")
	}
	if root.ctx.StartWindow(nil) {
		t.Fatal("StartWindow(nil) returned true")
	}
}

func TestStartWindowDeferredFromOnCreate(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	child := newTestWindow("child", &log)
	parent.onCreate = func(ctx *Context, _ *Bundle) {
		if !ctx.StartWindow(NewIntent(func() Window { return child })) {
			t.Error("StartWindow from OnCreate returned false")
		}
	}
	root, _, _ := newRootCore(t, parent)
	if child.ctx != nil {
		t.Fatal("child was created inside parent OnCreate instead of at a safe point")
	}
	root.flushUIState()
	if child.ctx == nil {
		t.Fatal("deferred child was not created")
	}
	if root.life.State() != StateShown {
		t.Fatalf("parent state = %v, want shown while child is active", root.life.State())
	}
	child.ctx.Finish()
	if root.life.State() != StateActive {
		t.Fatalf("parent state = %v, want active", root.life.State())
	}
}

func TestCloseParentCascadesToGrandchildren(t *testing.T) {
	log := []string{}
	rootWindow := newTestWindow("root", &log)
	child := newTestWindow("child", &log)
	grandchild := newTestWindow("grandchild", &log)
	root, _, _ := newRootCore(t, rootWindow)

	startChild(t, root, child)
	childCore := child.ctx.core
	if !child.ctx.StartWindow(NewIntent(func() Window { return grandchild })) {
		t.Fatal("child StartWindow returned false")
	}
	grandCore := grandchild.ctx.core
	if grandCore.life.State() != StateActive {
		t.Fatalf("grandchild state = %v", grandCore.life.State())
	}

	child.ctx.Finish()
	if !childCore.destroyed || !grandCore.destroyed {
		t.Fatalf("child destroyed=%v grandchild destroyed=%v, want both", childCore.destroyed, grandCore.destroyed)
	}
	if !root.visible || root.life.State() != StateActive {
		t.Fatalf("root visible=%v state=%v, want active", root.visible, root.life.State())
	}
}

func TestRootCloseClosesTreeAndQuits(t *testing.T) {
	log := []string{}
	rootWindow := newTestWindow("root", &log)
	child := newTestWindow("child", &log)
	grandchild := newTestWindow("grandchild", &log)
	root, host, backend := newRootCore(t, rootWindow)

	startChild(t, root, child)
	childCore := child.ctx.core
	if !child.ctx.StartWindow(NewIntent(func() Window { return grandchild })) {
		t.Fatal("child StartWindow returned false")
	}
	grandCore := grandchild.ctx.core

	root.ctx.Finish()
	if !root.destroyed || !childCore.destroyed || !grandCore.destroyed {
		t.Fatalf("destroyed root=%v child=%v grandchild=%v, want all", root.destroyed, childCore.destroyed, grandCore.destroyed)
	}
	if !host.closing {
		t.Fatal("host was not marked closing")
	}
	if !backend.quit {
		t.Fatal("backend was not quit")
	}
	if len(host.navQueue) != 0 {
		t.Fatalf("navigation queue = %v, want empty", host.navQueue)
	}
}

func TestStartRootWindowCreatesIndependentTask(t *testing.T) {
	log := []string{}
	first := newTestWindow("first", &log)
	second := newTestWindow("second", &log)
	root, host, backend := newRootCore(t, first)

	if !root.ctx.StartRootWindow(NewIntent(func() Window { return second })) {
		t.Fatal("StartRootWindow returned false")
	}
	if second.ctx == nil {
		t.Fatal("second root was not created")
	}
	secondCore := second.ctx.core
	if !secondCore.rootFlag || secondCore.parent != nil {
		t.Fatalf("second rootFlag=%v parent=%v", secondCore.rootFlag, secondCore.parent)
	}
	if len(host.rootSnapshot()) != 2 || len(backend.windows) != 2 {
		t.Fatalf("roots=%d windows=%d, want 2", len(host.rootSnapshot()), len(backend.windows))
	}
	if backend.opts.Parent != nil {
		t.Fatalf("root window Parent = %v, want nil", backend.opts.Parent)
	}
	if root.life.State() != StateShown || secondCore.life.State() != StateActive {
		t.Fatalf("first state=%v second state=%v", root.life.State(), secondCore.life.State())
	}

	root.finish()
	if !root.destroyed {
		t.Fatal("first root was not destroyed")
	}
	if secondCore.destroyed || host.closing || backend.quit {
		t.Fatalf("second destroyed=%v closing=%v quit=%v, want app still running",
			secondCore.destroyed, host.closing, backend.quit)
	}
	if host.root != secondCore {
		t.Fatal("scheduler root was not transferred to the remaining task")
	}

	secondCore.finish()
	if !secondCore.destroyed || !host.closing || !backend.quit {
		t.Fatalf("last root destroyed=%v closing=%v quit=%v", secondCore.destroyed, host.closing, backend.quit)
	}
}

func TestBackSemantics(t *testing.T) {
	log := []string{}
	parent := newTestWindow("parent", &log)
	root, _, _ := newRootCore(t, parent)

	parent.ctx.Back()
	if root.destroyed {
		t.Fatal("Back closed the root Window")
	}

	child := newTestWindow("child", &log)
	startChild(t, root, child)
	child.ctx.Back()
	if !child.ctx.core.destroyed {
		t.Fatal("Back did not close a non-root Window")
	}
	if root.life.State() != StateActive {
		t.Fatalf("parent state = %v, want active", root.life.State())
	}

	handled := newTestWindow("handled", &log)
	handled.backHandled = true
	startChild(t, root, handled)
	handled.ctx.Back()
	if handled.ctx.core.destroyed {
		t.Fatal("Back closed a Window that handled it")
	}
	handled.ctx.Finish()
}

func TestCloseRequestVeto(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	w.closeAllowed = false
	root, _, _ := newRootCore(t, w)

	if root.CloseRequested() {
		t.Fatal("CloseRequested returned true for a veto")
	}
	if root.destroyed {
		t.Fatal("vetoed close destroyed the Window")
	}
	w.closeAllowed = true
	if !root.CloseRequested() {
		t.Fatal("CloseRequested returned false after veto was lifted")
	}
	if !root.destroyed {
		t.Fatal("accepted close did not destroy the Window")
	}
}
