//go:build windows

// Package backend selects the native platform backend for the current OS.
package backend

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/win32"
)

// New returns the Win32 backend.
func New() (system.Backend, error) {
	return win32.New()
}
