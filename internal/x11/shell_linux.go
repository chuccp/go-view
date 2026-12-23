//go:build linux

package x11

import (
	"errors"
	"os/exec"
	"path/filepath"

	"github.com/chuccp/go-view/internal/system"
)

var _ system.ShellBackend = (*Platform)(nil)

// OpenExternal opens a URL through xdg-open.
func (p *Platform) OpenExternal(address string) error {
	return launch("xdg-open", address)
}

// OpenPath opens a path through xdg-open.
func (p *Platform) OpenPath(path string) error {
	return launch("xdg-open", path)
}

// ShowInFolder opens the containing directory.
func (p *Platform) ShowInFolder(path string) error {
	return launch("xdg-open", filepath.Dir(path))
}

// Trash uses the freedesktop trash implementation from gio.
func (p *Platform) Trash(path string) error {
	return launch("gio", "trash", "--", path)
}

// Beep rings the X11 bell.
func (p *Platform) Beep() error {
	if p == nil || p.display == 0 || xBell == nil {
		return errors.New("goview: X11 bell is unavailable")
	}
	xBell(p.display, 0)
	xFlush(p.display)
	return nil
}

func launch(name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return err
	}
	command := exec.Command(name, args...)
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
