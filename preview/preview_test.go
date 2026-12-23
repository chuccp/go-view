package preview

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func TestRenderLayout(t *testing.T) {
	frame, err := Render(Options{
		FS: fstest.MapFS{
			"layout/main.xml": &fstest.MapFile{Data: []byte(
				`<LinearLayout orientation="vertical"><TextView text="Preview" /></LinearLayout>`,
			)},
		},
		Width:  320,
		Height: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if frame.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("frame bounds = %v", frame.Bounds())
	}
}

func TestWatchRendersLayoutChanges(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "layout"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "layout", "main.xml")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`<TextView text="one" />`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	updates := 0
	err := Watch(ctx, Options{Dir: dir, Interval: 20 * time.Millisecond}, func(frame *image.RGBA, err error) error {
		if err != nil {
			return err
		}
		if frame == nil {
			t.Fatal("nil frame without error")
		}
		updates++
		if updates == 1 {
			write(`<TextView text="second version" />`)
			return nil
		}
		cancel()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updates != 2 {
		t.Fatalf("updates = %d, want 2", updates)
	}
}
