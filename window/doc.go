// Package window implements the application and Window layer of go-view:
// Application, Window and its per-window Context, lifecycle state and
// observers, Bundle/Intent, the parent-child window tree and the native
// message-loop bootstrap.
//
// This package is the implementation layer behind the root goview package, not
// an application-facing API. The root package aliases its exported types and
// constructors so applications have a single import path:
//
//	github.com/chuccp/go-view
//
// Platform models and adapters live in device and system; this package keeps
// only the window-host adapters that bind them to Context. Retained views,
// layout, drawing, events and XML inflation live in view; goroutine and request
// helpers live in async. Native OS code is private under internal/system.
package window
