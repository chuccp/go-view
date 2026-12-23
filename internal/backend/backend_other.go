//go:build !windows && !darwin && !linux

// Package backend selects the native platform backend for the current OS.
package backend

import (
	"errors"

	"github.com/chuccp/go-view/internal/system"
)

// New reports that no native backend exists on this OS yet.
func New() (system.Backend, error) {
	return nil, errors.New("goview: the native window backend is currently implemented on Windows, macOS and Linux/X11")
}
