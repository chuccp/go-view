//go:build linux

// Package backend selects the native platform backend for the current OS.
package backend

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/x11"
)

// New returns the experimental pure Go X11 backend.
func New() (system.Backend, error) {
	return x11.New()
}
