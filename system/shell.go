package system

import (
	"errors"
	"net/url"
	"strings"

	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/util"
)

// ShellAdapter is the desktop shell integration adapter.
type ShellAdapter interface {
	Supported() bool
	OpenExternal(url string) error
	OpenPath(path string) error
	ShowInFolder(path string) error
	Trash(path string) error
	Beep() error
}

// ShellBackend is the platform contract consumed by ShellManager.
type ShellBackend interface {
	Supported() bool
	IsUIThread() bool
	OpenExternal(address string) error
	OpenPath(path string) error
	ShowInFolder(path string) error
	Trash(path string) error
	Beep() error
}

var _ ShellAdapter = (*ShellManager)(nil)

// ShellManager opens files, URLs and desktop locations.
type ShellManager struct {
	backend ShellBackend
}

// NewShellManager creates a shell manager backed by backend. A nil backend
// yields an unsupported manager.
func NewShellManager(backend ShellBackend) *ShellManager {
	return &ShellManager{backend: backend}
}

// Supported reports whether the backend implements shell integration.
func (s *ShellManager) Supported() bool {
	return s != nil && s.backend != nil && s.backend.Supported()
}

// OpenExternal opens an http, https or mailto URL in the default handler.
func (s *ShellManager) OpenExternal(address string) error {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme == "" {
		return errors.New("goview: invalid external URL")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "mailto":
	default:
		return errors.New("goview: unsupported external URL scheme")
	}
	backend, err := s.requireBackend()
	if err != nil {
		return err
	}
	return backend.OpenExternal(parsed.String())
}

// OpenPath opens a file or directory in its default application.
func (s *ShellManager) OpenPath(path string) error {
	path, err := util.CleanAbsolutePath(path)
	if err != nil {
		return err
	}
	backend, err := s.requireBackend()
	if err != nil {
		return err
	}
	return backend.OpenPath(path)
}

// ShowInFolder reveals a path in the platform file manager.
func (s *ShellManager) ShowInFolder(path string) error {
	path, err := util.CleanAbsolutePath(path)
	if err != nil {
		return err
	}
	backend, err := s.requireBackend()
	if err != nil {
		return err
	}
	return backend.ShowInFolder(path)
}

// Trash moves a path to the system trash. It never permanently deletes.
func (s *ShellManager) Trash(path string) error {
	path, err := util.CleanAbsolutePath(path)
	if err != nil {
		return err
	}
	backend, err := s.requireBackend()
	if err != nil {
		return err
	}
	return backend.Trash(path)
}

// Beep plays the system alert sound.
func (s *ShellManager) Beep() error {
	backend, err := s.requireBackend()
	if err != nil {
		return err
	}
	return backend.Beep()
}

func (s *ShellManager) requireBackend() (ShellBackend, error) {
	if s == nil || s.backend == nil {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	if !s.backend.IsUIThread() {
		return nil, internalsystem.ErrAdapterUIThread
	}
	if !s.backend.Supported() {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	return s.backend, nil
}
