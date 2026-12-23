package window

import (
	"testing"
	"time"
)

func TestWindowContextCancelsOnClose(t *testing.T) {
	log := []string{}
	w := newTestWindow("context", &log)
	root, _, _ := newRootCore(t, w)
	lifecycle := root.ctx
	root.finish()
	select {
	case <-lifecycle.Done():
	case <-time.After(time.Second):
		t.Fatal("window close did not cancel lifecycle context")
	}
}

func TestWindowRecreateReplacesContext(t *testing.T) {
	log := []string{}
	w := newTestWindow("context", &log)
	root, _, _ := newRootCore(t, w)
	oldContext := root.ctx
	root.ctx.Recreate()
	newContext := root.ctx
	select {
	case <-oldContext.Done():
	case <-time.After(time.Second):
		t.Fatal("recreate did not cancel old lifecycle context")
	}
	if newContext.Done() == oldContext.Done() || newContext.Err() != nil {
		t.Fatal("recreate did not install a fresh lifecycle context")
	}
	root.finish()
}
