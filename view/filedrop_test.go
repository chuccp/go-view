package view

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestFileDropBindsMultipleViewsAndCanRebind(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	row := NewLinearLayout(ctx, Horizontal)
	first := NewFrameLayout(ctx)
	second := NewFrameLayout(ctx)
	row.AddView(first, LayoutParams{Width: 0, Height: MatchParent, Weight: 1})
	row.AddView(second, LayoutParams{Width: 0, Height: MatchParent, Weight: 1})
	root.SetContent(row)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	var entered int
	var left int
	var droppedOn *View
	var delivered []string
	drop := NewFileDrop(ctx).
		SetFileFilter(func(path string) bool { return strings.HasSuffix(path, ".mp4") }).
		OnDragEnter(func(_ *View, event *DragEvent) {
			entered++
			event.Accepted = true
		}).
		OnDragLeave(func(*View, *DragEvent) {
			left++
		}).
		OnDrop(func(target *View, event *DragEvent) {
			droppedOn = target
			delivered = append([]string(nil), event.Data.Files...)
		})
	if err := drop.BindViews(first, second); err != nil {
		t.Fatal(err)
	}

	paths := []string{"/media/clip.mp4", "/media/notes.txt"}
	data := TransferData{Files: paths}
	if !host.DragEnter(data, 20, 20) {
		t.Fatal("first view did not accept a compatible drag")
	}
	if !host.Drop(data, 20, 20) {
		t.Fatal("first view did not accept a compatible drop")
	}
	if droppedOn != first.BaseView() || !reflect.DeepEqual(delivered, paths[:1]) {
		t.Fatalf("first drop = %p / %#v", droppedOn, delivered)
	}

	if !host.DragEnter(data, 220, 20) || !host.Drop(data, 220, 20) {
		t.Fatal("second view did not accept the same binding")
	}
	if droppedOn != second.BaseView() {
		t.Fatalf("second drop target = %p, want %p", droppedOn, second.BaseView())
	}

	replacement := NewFrameLayout(ctx)
	row.AddView(replacement, LayoutParams{Width: 0, Height: MatchParent, Weight: 1})
	host.Paint(canvas)
	if err := drop.RebindView(first, replacement); err != nil {
		t.Fatal(err)
	}
	if !host.DragEnter(data, 220, 20) || !host.Drop(data, 220, 20) {
		t.Fatal("replacement view did not accept the rebound binding")
	}
	if droppedOn != replacement.BaseView() {
		t.Fatalf("rebound drop target = %p, want %p", droppedOn, replacement.BaseView())
	}
	if !host.DragEnter(data, 220, 20) {
		t.Fatal("replacement view did not accept a drag for leave testing")
	}
	if host.DragOver(data, 20, 20) {
		t.Fatal("unbound first view accepted drag movement")
	}
	if !drop.UnbindView(second) {
		t.Fatal("second view was not unbound")
	}
	if host.DragEnter(data, 120, 20) {
		t.Fatal("unbound second view still accepted a drag")
	}

	drop.Close()
	if host.DragEnter(data, 220, 20) {
		t.Fatal("closed FileDrop still accepted a drag")
	}
	if entered < 3 {
		t.Fatalf("enter callbacks = %d, want at least 3", entered)
	}
	if left < 1 {
		t.Fatalf("leave callbacks = %d, want at least 1", left)
	}
}

func TestFileDropValidatesWindowContext(t *testing.T) {
	ctx := &testContext{}
	otherCtx := &testContext{}
	target := NewFrameLayout(otherCtx)
	drop := NewFileDrop(ctx)
	if err := drop.BindView(target); !errors.Is(err, ErrFileDropWindow) {
		t.Fatalf("BindView error = %v, want ErrFileDropWindow", err)
	}
	drop.Close()
}

func TestFileDropCallbackCanRejectDrag(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	target := NewFrameLayout(ctx)
	root.SetContent(target)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	drop := NewFileDrop(ctx).
		OnDragEnter(func(_ *View, event *DragEvent) {
			event.Accepted = false
		})
	if err := drop.BindView(target); err != nil {
		t.Fatal(err)
	}
	if host.DragEnter(TransferData{Files: []string{"/media/clip.mp4"}}, 20, 20) {
		t.Fatal("drag was accepted despite callback rejection")
	}
	drop.Close()
}
