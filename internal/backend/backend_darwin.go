//go:build darwin

// Package backend selects the native platform backend for the current OS.
package backend

import (
	"github.com/chuccp/go-view/internal/cocoa"
	"github.com/chuccp/go-view/internal/system"
)

// New returns the AppKit backend.
func New() (system.Backend, error) {
	return cocoa.New()
}
