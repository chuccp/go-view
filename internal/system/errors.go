package system

import (
	"errors"
)

var (
	// ErrAdapterUnsupported reports a missing native adapter.
	ErrAdapterUnsupported = errors.New("goview: adapter is not supported by this backend")
	// ErrAdapterUIThread reports an off-thread native adapter call.
	ErrAdapterUIThread = errors.New("goview: adapter must be called on the UI thread")
)
