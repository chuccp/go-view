// Package goview is the public application entry point of go-view.
//
// Applications import this package for Application, Window and its per-window
// Context, lifecycle observers, Bundle/Intent, the parent-child window tree
// with StartWindow and StartWindowForResult, the chainable UI entry point and
// the native window message loop. Views save and restore identified state
// across Context.Recreate; Configuration and WindowController.SetTheme/SetLocale
// update windows in place. Retained views, layout, drawing, events and XML inflation
// live in the view subpackage; background goroutines and request helpers live in
// async. Windows do not need to embed a base type: OnCreate receives the Window
// Context, and other lifecycle callbacks are optional interfaces.
//
// The public split is:
//
//	github.com/chuccp/go-view         public entry point, aliases, Run
//	github.com/chuccp/go-view/view    views, layout, canvas, events, resources
//	github.com/chuccp/go-view/event   Window and View subscription handles
//	github.com/chuccp/go-view/device  device status models and Manager
//	github.com/chuccp/go-view/system  desktop adapters, managers and host info
//	github.com/chuccp/go-view/async   goroutine entry, AsyncTask, LatestAsync
//
// The Window implementation lives in the window subpackage. Its exported
// symbols back the aliases here; applications should import goview, not window.
// Native OS code is private under internal/cocoa, internal/win32 and
// internal/x11; contracts they implement live in internal/system.
package goview
