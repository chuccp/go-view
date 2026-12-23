package window

// Window is one page and one native top-level window. Every Window must
// implement OnCreate; it receives the Window Context that owns view-building,
// Post, lifecycle and window APIs. A Window does not need to embed any base
// type.
//
// Other lifecycle callbacks are optional capability interfaces:
//
//	type MainWindow struct{}
//
//	func (w *MainWindow) OnCreate(ctx *goview.Context, saved *goview.Bundle) {
//	    root := view.NewLinearLayout(ctx, view.Vertical)
//	    ctx.SetContentView(root)
//	}
//
//	func (w *MainWindow) OnActivate() { /* optional */ }
type Window interface {
	OnCreate(ctx *Context, saved *Bundle)
}

// Window lifecycle callbacks describe two independent dimensions: whether the
// window is visible (Created/Shown) and whether it has focus (Active).
//
//	OnCreate  -> OnShow -> OnActivate -> OnDeactivate -> OnHide -> OnDestroy
//
// OnShow and OnHide mark visibility changes; OnActivate and OnDeactivate mark
// focus changes. They may interleave: a window can be shown while unfocused or
// deactivated before it is hidden. OnHide is called before the window becomes
// invisible, and OnDestroy is always last.

// ShowListener receives OnShow (Created -> Shown) when the window becomes
// visible.
type ShowListener interface{ OnShow() }

// ActivateListener receives OnActivate (Shown -> Active) when the window gains
// focus.
type ActivateListener interface{ OnActivate() }

// DeactivateListener receives OnDeactivate (Active -> Shown) when the window
// loses focus.
type DeactivateListener interface{ OnDeactivate() }

// HideListener receives OnHide (Shown -> Created) when the window becomes
// invisible.
type HideListener interface{ OnHide() }

// DestroyListener receives OnDestroy.
type DestroyListener interface{ OnDestroy() }

// SaveStateListener participates in OnSaveInstanceState.
type SaveStateListener interface{ OnSaveInstanceState(out *Bundle) }

// RestoreStateListener receives state restored after Recreate.
type RestoreStateListener interface{ OnRestoreInstanceState(saved *Bundle) }

// ConfigurationListener receives in-place environment changes.
type ConfigurationListener interface{ OnConfigurationChanged(cfg *Configuration) }

// FocusListener receives native activation changes.
type FocusListener interface{ OnWindowFocusChanged(focused bool) }

// NewIntentListener receives an Intent for an existing window. It is not
// dispatched yet; navigation currently always creates a new window.
type NewIntentListener interface{ OnNewIntent(intent *Intent) }

// BackListener can consume the back/Escape action. Returning false applies
// the default: the root Window does nothing, a non-root Window closes.
type BackListener interface{ OnBackPressed() bool }

// CloseRequester lets a Window veto a title-bar close. Returning false cancels
// the close. A Window that does not implement it accepts the close.
type CloseRequester interface {
	OnCloseRequested() bool
}
