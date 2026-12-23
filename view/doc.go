// Package view is the retained-mode core of go-view.
//
// Views are created once and kept; setters mutate them and enqueue
// composition/layout/property/draw notifications on a RefreshQueue. The UI loop
// drains the queue, runs at most one layout pass, updates immutable SceneNode
// snapshots and publishes at most one FrameScene. No setter draws directly.
//
// The package provides the view tree, measurement/layout, the Canvas
// interface, DOM/JS-style events, the resources directory, values, XML layout
// inflation and ViewHost, the boundary the application/Window layer uses to
// attach a content tree and route input.
//
// This package contains no Window lifecycle or native OS code. The Window
// implementation lives in the window subpackage and is re-exported by the root
// goview package; background request helpers live in the async package.
package view
