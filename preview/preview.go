// Package preview renders resource layouts with the headless backend and can
// watch a resource directory for live layout iteration.
package preview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/view"
)

// Options configures a headless layout preview.
type Options struct {
	Dir          string
	FS           fs.FS
	Layout       string
	Width        int
	Height       int
	MaxDimension int
	Theme        *view.Theme
	Interval     time.Duration
}

// Render renders one layout without opening a native window.
func Render(options Options) (*image.RGBA, error) {
	source, err := resourceFS(options)
	if err != nil {
		return nil, err
	}
	layout := options.Layout
	if layout == "" {
		layout = "main"
	}
	width := options.Width
	if width <= 0 {
		width = 800
	}
	height := options.Height
	if height <= 0 {
		height = 600
	}
	shot := &goview.ScreenshotOptions{MaxDimension: options.MaxDimension}
	buildOptions := []goview.Option{
		goview.WithHeadless(nil),
		goview.WithSize(width, height),
		goview.WithResourceFS(source),
		goview.WithScreenshot(shot),
		goview.WithRootWindow(func() goview.Window { return &layoutWindow{layout: layout} }),
	}
	if options.Theme != nil {
		buildOptions = append(buildOptions, goview.WithTheme(options.Theme))
	}
	if err := goview.New(buildOptions...).Run(); err != nil {
		return nil, err
	}
	if shot.Image == nil {
		return nil, errors.New("preview: headless render produced no image")
	}
	return shot.Image, nil
}

// Watch renders initially and again whenever files under Options.Dir change.
// A nil image with a non-nil error reports a transient resource/layout error;
// the watcher continues after the callback returns nil.
func Watch(ctx context.Context, options Options, onUpdate func(*image.RGBA, error) error) error {
	if options.Dir == "" {
		return errors.New("preview: Watch requires Dir")
	}
	interval := options.Interval
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	initial, err := snapshotDir(options.Dir)
	if err != nil {
		return err
	}
	frame, renderErr := Render(options)
	if err := onUpdate(frame, renderErr); err != nil {
		return err
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			current, err := snapshotDir(options.Dir)
			if err != nil {
				if callbackErr := onUpdate(nil, err); callbackErr != nil {
					return callbackErr
				}
				continue
			}
			if equalSnapshot(initial, current) {
				continue
			}
			initial = current
			frame, renderErr := Render(options)
			if err := onUpdate(frame, renderErr); err != nil {
				return err
			}
		}
	}
}

type layoutWindow struct {
	layout string
}

func (w *layoutWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	ctx.GetContentViewLayout(w.layout)
}

func resourceFS(options Options) (fs.FS, error) {
	if options.FS != nil {
		return options.FS, nil
	}
	if options.Dir == "" {
		return nil, errors.New("preview: Dir or FS is required")
	}
	info, err := os.Stat(options.Dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("preview: %s is not a directory", options.Dir)
	}
	return os.DirFS(options.Dir), nil
}

type fileStamp struct {
	path    string
	size    int64
	modTime time.Time
}

func snapshotDir(root string) ([]fileStamp, error) {
	var files []fileStamp
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, fileStamp{
			path:    relative,
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b fileStamp) int { return cmp.Compare(a.path, b.path) })
	return files, nil
}

func equalSnapshot(a, b []fileStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].path != b[i].path || a[i].size != b[i].size || !a[i].modTime.Equal(b[i].modTime) {
			return false
		}
	}
	return true
}
